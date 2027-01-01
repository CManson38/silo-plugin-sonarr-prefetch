package prefetch

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"
)

func TestHolyArrsPrefetchTargetsMissingVersions(t *testing.T) {
	var monitored, searched []int
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != "holyarrs-key" {
			t.Error("HolyArrs API key missing from header")
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /holyarrs/api/v1/library/search":
			if r.URL.Query().Get("q") != "Test & Show" || r.URL.Query().Get("kind") != "show" {
				t.Errorf("unexpected library lookup: %s", r.URL.RawQuery)
			}
			fmt.Fprint(w, `{"titles":[{"id":7,"name":"Localized Show","other_names":["Test & Show"],"tags":["prefetch"]}]}`)
		case "GET /holyarrs/api/v1/titles/7/episodes":
			fmt.Fprint(w, `{"episodes":[
				{"id":1,"season":1,"episode":1},
				{"id":2,"season":1,"episode":2,"air_date":"2026-12-01T00:00:00Z","slots":[{"id":20,"version_id":1,"file_id":50},{"id":21,"version_id":2}]},
				{"id":3,"season":2,"episode":1,"air_date":"2026-12-01T00:00:00Z","keep_up_to_date":true,"slots":[{"id":31,"version_id":2}]},
				{"id":4,"season":2,"episode":2,"air_date":"2027-02-01T00:00:00Z","slots":[{"id":41,"version_id":2}]},
				{"id":5,"season":2,"episode":3,"air_date":"2026-12-01T00:00:00Z","slots":[{"id":51,"version_id":2}]}
			]}`)
		case "GET /holyarrs/api/v1/downloads/view":
			fmt.Fprint(w, `{"downloads":[{"phase":"downloading","episodes":[{"slot_id":31}]},{"phase":"done","episodes":[{"slot_id":21}]}]}`)
		case "PUT /holyarrs/api/v1/episodes/2", "PUT /holyarrs/api/v1/episodes/4":
			var body struct {
				VersionID int  `json:"version_id"`
				Keep      bool `json:"keep_up_to_date"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || !body.Keep || body.VersionID != 2 {
				t.Errorf("unexpected monitoring request: %+v, %v", body, err)
			}
			monitored = append(monitored, int(r.URL.Path[len(r.URL.Path)-1]-'0'))
		case "POST /holyarrs/api/v1/titles/7/search":
			var body struct {
				SlotID    int `json:"slot_id"`
				VersionID int `json:"version_id"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.VersionID != 2 {
				t.Errorf("unexpected search request: %+v, %v", body, err)
			}
			searched = append(searched, body.SlotID)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
			http.NotFound(w, r)
		}
	}))
	defer host.Close()

	cfg := Config{Enabled: true, SiloAPIKey: "silo-key", EpisodesAhead: 3, UseHolyArrs: true,
		HolyArrsURL: host.URL + "/holyarrs", HolyArrsAPIKey: "holyarrs-key", IncludeTags: "prefetch"}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	processor := NewProcessor(host.Client())
	processor.Now = func() time.Time { return time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC) }
	first := 1
	session := Session{SessionID: "one", MediaType: "episode", SeriesName: "Test & Show", SeasonNumber: &first, EpisodeNumber: &first}
	results, err := processor.Process(context.Background(), cfg, session)
	if err != nil || len(results) != 1 || !reflect.DeepEqual(results[0].SearchedSlots, []int{21}) {
		t.Fatalf("unexpected results: %+v, %v", results, err)
	}
	if !reflect.DeepEqual(monitored, []int{2, 4}) || !reflect.DeepEqual(searched, []int{21}) {
		t.Fatalf("monitored %v, searched %v", monitored, searched)
	}
	// A different session can reach the same episode before the first search appears in the queue.
	session.SessionID = "two"
	if _, err := processor.Process(context.Background(), cfg, session); err != nil || len(searched) != 1 {
		t.Fatalf("repeated a recent search: %v, %v", searched, err)
	}
}
