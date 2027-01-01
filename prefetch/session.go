package prefetch

import (
	"encoding/json"
	"math"
	"strings"
)

// Session follows Silo's native /api/v2/admin/sessions response. Identity
// filters can name either an account or a household profile.
type Session struct {
	SessionID       string  `json:"session_id"`
	MediaType       string  `json:"media_type"`
	SeriesName      string  `json:"series_name"`
	SeasonNumber    *int    `json:"season_number"`
	EpisodeNumber   *int    `json:"episode_number"`
	UserID          string  `json:"user_id"`
	Username        string  `json:"username"`
	ProfileID       string  `json:"profile_id"`
	ProfileName     string  `json:"profile_name"`
	IsPaused        bool    `json:"is_paused"`
	PositionSeconds float64 `json:"position_seconds"`
	FileDuration    *int    `json:"file_duration"`
}

func (s *Session) UnmarshalJSON(data []byte) error {
	type sessionFields Session
	var wire struct {
		sessionFields
		SeriesTitle string `json:"series_title"`
	}
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	*s = Session(wire.sessionFields)
	if title := strings.TrimSpace(wire.SeriesTitle); title != "" {
		s.SeriesName = title
	}
	return nil
}

func (s Session) eligibleForPrefetch(c Config) bool {
	return c.Enabled && c.permitsUser(s) && !s.IsPaused &&
		(strings.EqualFold(s.MediaType, "series") || strings.EqualFold(s.MediaType, "episode")) &&
		s.SeriesName != "" && s.SeasonNumber != nil && s.EpisodeNumber != nil &&
		*s.SeasonNumber > 0 && *s.EpisodeNumber > 0
}

// Silo reports position and file duration in seconds. This is playback
// progress, including resumed/seeked positions, rather than elapsed watch time.
func (s Session) reachedProgress(percent int) bool {
	if percent == 0 {
		return true
	}
	if s.FileDuration == nil || *s.FileDuration <= 0 || s.PositionSeconds < 0 || math.IsNaN(s.PositionSeconds) || math.IsInf(s.PositionSeconds, 0) {
		return false
	}
	return s.PositionSeconds/float64(*s.FileDuration)*100 >= float64(percent)
}
