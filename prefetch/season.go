package prefetch

import "fmt"

// nextSeasonAtFinale requires the playing episode to exist in the backend's
// guide and to be the last regular episode of its season.
func nextSeasonAtFinale(episodes []Episode, session Session) []Episode {
	season, number := *session.SeasonNumber, *session.EpisodeNumber
	var playingEpisodeFound bool
	var next []Episode
	for _, episode := range episodes {
		if episode.ID <= 0 || episode.Season <= 0 || episode.Number <= 0 {
			continue
		}
		switch episode.Season {
		case season:
			if episode.Number > number {
				return nil
			}
			playingEpisodeFound = playingEpisodeFound || episode.Number == number
		case season + 1:
			next = append(next, episode)
		}
	}
	if !playingEpisodeFound {
		return nil
	}
	return next
}

func seasonSearchKey(instance string, seriesID, season int) string {
	return fmt.Sprintf("%s:season:%d:%d", instance, seriesID, season)
}
