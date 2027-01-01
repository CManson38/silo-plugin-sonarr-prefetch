package prefetch

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

type HolyArrs struct {
	URL, APIKey string
	Client      *http.Client
}

type holyTitle struct {
	ID           int      `json:"id"`
	Name         string   `json:"name"`
	ProviderName string   `json:"provider_name"`
	OtherNames   []string `json:"other_names"`
	Tags         []string `json:"tags"`
}

type holyEpisode struct {
	ID           int        `json:"id"`
	Season       int        `json:"season"`
	Number       int        `json:"episode"`
	AirDate      *time.Time `json:"air_date"`
	KeepUpToDate bool       `json:"keep_up_to_date"`
	Dropped      bool       `json:"dropped"`
	OutsideOrder bool       `json:"outside_order"`
	Slots        []holySlot `json:"slots"`
}

type holySlot struct {
	ID           int   `json:"id"`
	VersionID    int   `json:"version_id"`
	FileID       *int  `json:"file_id"`
	FileMissing  bool  `json:"file_missing"`
	KeepUpToDate *bool `json:"keep_up_to_date"`
}

func (s holySlot) needsFile() bool {
	return s.ID > 0 && s.VersionID > 0 && (s.FileID == nil || s.FileMissing)
}

func (h HolyArrs) call(ctx context.Context, method, path string, body, out any) error {
	return request(ctx, h.Client, h.URL, h.APIKey, "HolyArrs", method, "/api/v1"+path, body, out)
}

func (h HolyArrs) Check(ctx context.Context) error {
	var tags any
	return h.call(ctx, "GET", "/tags", nil, &tags)
}

func (h HolyArrs) Prefetch(ctx context.Context, session Session, cfg Config, now time.Time, recent map[string]time.Time) (Result, error) {
	result := Result{Instance: "HolyArrs", Series: session.SeriesName}
	requested := strings.TrimSpace(session.SeriesName)
	var matchesInLibrary struct {
		Titles []holyTitle `json:"titles"`
	}
	if err := h.call(ctx, "GET", "/library/search?kind=show&q="+url.QueryEscape(requested), nil, &matchesInLibrary); err != nil {
		return result, err
	}
	var title holyTitle
	for _, candidate := range matchesInLibrary.Titles {
		names := append([]string{candidate.Name, candidate.ProviderName}, candidate.OtherNames...)
		if candidate.ID <= 0 || !matches([]string{requested}, names...) {
			continue
		}
		if title.ID != 0 {
			result.Reason = "ambiguous series title; skipped"
			return result, nil
		}
		title = candidate
	}
	if title.ID == 0 {
		result.Reason = "series not found"
		return result, nil
	}
	// HolyArrs caps the Library search at 24 titles. A full result could
	// hide another match, so avoid changing monitoring in that case.
	if len(matchesInLibrary.Titles) >= 24 {
		result.Reason = "series search reached its result limit; skipped"
		return result, nil
	}
	if matches(list(cfg.ExcludeTags), title.Tags...) || (len(list(cfg.IncludeTags)) > 0 && !matches(list(cfg.IncludeTags), title.Tags...)) {
		result.Reason = "excluded by tags"
		return result, nil
	}

	titlePath := fmt.Sprintf("/titles/%d", title.ID)
	var guide struct {
		Episodes []holyEpisode `json:"episodes"`
	}
	if err := h.call(ctx, "GET", titlePath+"/episodes", nil, &guide); err != nil {
		return result, err
	}
	byID := make(map[int]holyEpisode, len(guide.Episodes))
	ordered := make([]Episode, 0, len(guide.Episodes))
	for _, episode := range guide.Episodes {
		if episode.OutsideOrder {
			continue
		}
		byID[episode.ID] = episode
		ordered = append(ordered, Episode{ID: episode.ID, Season: episode.Season, Number: episode.Number})
	}
	if cfg.Mode == ModeNextSeason {
		next := nextSeasonAtFinale(ordered, session)
		if len(next) == 0 {
			result.Reason = "waiting for the finale and a known next season"
			return result, nil
		}
		if !slices.ContainsFunc(next, func(e Episode) bool {
			episode := byID[e.ID]
			return !episode.Dropped && slices.ContainsFunc(episode.Slots, holySlot.needsFile)
		}) {
			result.Reason = "next season has no missing Versions"
			return result, nil
		}
		season := next[0].Season
		key := seasonSearchKey(result.Instance, title.ID, season)
		if now.Sub(recent[key]) < searchCooldown {
			result.Reason = "next season recently searched"
			return result, nil
		}
		if err := h.call(ctx, "POST", titlePath+"/search", map[string]int{"season": season}, nil); err != nil {
			return result, err
		}
		recent[key] = now
		result.SearchedSeason = season
		result.Reason = "next season search submitted"
		return result, nil
	}
	window := Window(ordered, *session.SeasonNumber, *session.EpisodeNumber, cfg.EpisodesAhead)
	var queued map[int]bool
	for _, entry := range window {
		episode := byID[entry.ID]
		if episode.Dropped {
			continue
		}
		monitored := false
		searched := false
		for _, slot := range episode.Slots {
			if !slot.needsFile() {
				continue
			}
			if (slot.KeepUpToDate == nil && !episode.KeepUpToDate) || (slot.KeepUpToDate != nil && !*slot.KeepUpToDate) {
				body := map[string]any{"version_id": slot.VersionID, "keep_up_to_date": true}
				if err := h.call(ctx, "PUT", fmt.Sprintf("/episodes/%d", episode.ID), body, nil); err != nil {
					return result, err
				}
			}
			monitored = true
			key := "HolyArrs:" + strconv.Itoa(slot.ID)
			if episode.AirDate == nil || episode.AirDate.After(now) || now.Sub(recent[key]) < searchCooldown {
				continue
			}
			if queued == nil {
				var err error
				queued, err = h.queuedSlots(ctx)
				if err != nil {
					return result, err
				}
			}
			if queued[slot.ID] {
				continue
			}
			body := map[string]any{"slot_id": slot.ID, "version_id": slot.VersionID}
			if err := h.call(ctx, "POST", titlePath+"/search", body, nil); err != nil {
				return result, err
			}
			recent[key] = now
			result.SearchedSlots = append(result.SearchedSlots, slot.ID)
			searched = true
		}
		if monitored {
			result.Monitored = append(result.Monitored, episode.ID)
		}
		if searched {
			result.Searched = append(result.Searched, episode.ID)
		}
	}
	switch {
	case len(result.SearchedSlots) > 0:
		result.Reason = "missing Versions monitored and searches submitted"
	case len(result.Monitored) > 0:
		result.Reason = "missing Versions monitored; unaired, queued, or recently searched"
	default:
		result.Reason = "episode window already available or series ended"
	}
	return result, nil
}

func (h HolyArrs) queuedSlots(ctx context.Context) (map[int]bool, error) {
	var view struct {
		Downloads []struct {
			Phase    string `json:"phase"`
			Episodes []struct {
				SlotID int `json:"slot_id"`
			} `json:"episodes"`
		} `json:"downloads"`
	}
	if err := h.call(ctx, "GET", "/downloads/view?outside_limit=1", nil, &view); err != nil {
		return nil, err
	}
	queued := map[int]bool{}
	for _, download := range view.Downloads {
		switch download.Phase {
		case "done", "failed", "vanished", "removed":
			continue
		}
		for _, episode := range download.Episodes {
			queued[episode.SlotID] = true
		}
	}
	return queued, nil
}
