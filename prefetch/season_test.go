package prefetch

import (
	"reflect"
	"testing"
)

func TestNextSeasonAtFinale(t *testing.T) {
	guide := []Episode{
		{ID: 30, Season: 3, Number: 1},
		{ID: 21, Season: 2, Number: 1},
		{ID: 8, Season: 1, Number: 8},
		{ID: 7, Season: 1, Number: 7},
		{ID: 5, Season: 0, Number: 9},
		{ID: 6, Season: 1, Number: 0},
		{ID: 0, Season: 1, Number: 10},
	}
	for _, tc := range []struct {
		name   string
		guide  []Episode
		number int
		want   []Episode
	}{
		{"finale selects only the next season", guide, 8, guide[1:2]},
		{"earlier episode", guide, 7, nil},
		{"playing episode absent from guide", guide, 9, nil},
		{"season gap", append([]Episode{guide[0]}, guide[2:]...), 8, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			session := playing()
			session.EpisodeNumber = ptr(tc.number)
			if got := nextSeasonAtFinale(tc.guide, session); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("selected %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestPrefetchModeConfiguration(t *testing.T) {
	cfg, err := DecodeConfig([]byte(`{"silo_api_key":"key","sonarr_url":"http://sonarr","sonarr_api_key":"key","episodes_ahead":5}`))
	if err != nil || cfg.Mode != ModeEpisodesAhead || cfg.EpisodesAhead != 5 || cfg.Validate() != nil {
		t.Fatalf("legacy settings did not keep the saved episode count: %+v, %v", cfg, err)
	}
	cfg.Mode = ModeNextSeason
	cfg.EpisodesAhead = 0
	if err := cfg.Validate(); err != nil {
		t.Fatalf("next-season mode should work without an episode count: %v", err)
	}
	cfg.Mode = "unknown"
	if cfg.Validate() == nil {
		t.Fatal("accepted an unknown prefetch mode")
	}
}
