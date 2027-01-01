package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	pluginv1 "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginproto/silo/plugin/v1"
	configsdk "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginsdk/config"
	manifestsdk "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginsdk/manifest"
	runtimesdk "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginsdk/runtime"
	"github.com/hashicorp/go-hclog"
	"github.com/hashicorp/go-plugin"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/structpb"
)

type testRuntimeHost struct {
	pluginv1.UnimplementedRuntimeHostServer
	address string
	calls   atomic.Int32
}

func (h *testRuntimeHost) GetHostInfo(context.Context, *pluginv1.GetHostInfoRequest) (*pluginv1.GetHostInfoResponse, error) {
	h.calls.Add(1)
	return &pluginv1.GetHostInfoResponse{InternalBaseUrl: h.address}, nil
}

func TestBuiltPluginHandshakeAndPlaybackEvent(t *testing.T) {
	// Build and launch the real executable, then use the same SDK transport as Silo.
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	binary := filepath.Join(t.TempDir(), "plugin"+ext)
	build := exec.Command(filepath.Join(runtime.GOROOT(), "bin", "go"+ext), "build", "-o", binary, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build plugin: %v\n%s", err, out)
	}
	output, err := exec.Command(binary, "manifest").Output()
	if err != nil {
		t.Fatal(err)
	}
	var manifest pluginv1.PluginManifest
	if err = protojson.Unmarshal(output, &manifest); err != nil {
		t.Fatal(err)
	}
	if err = manifestsdk.Validate(&manifest); err != nil {
		t.Fatal(err)
	}
	if err = manifestsdk.ValidateCatalogPresentation(&manifest, "https://github.com/CManson38/silo-plugin-sonarr-prefetch"); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(binary)
	sum := sha256.Sum256(data)
	if manifest.Checksum != hex.EncodeToString(sum[:]) {
		t.Fatal("self-reported binary checksum mismatch")
	}
	if manifest.PluginId != "community.requests.prefetch" {
		t.Fatal("wrong plugin identity")
	}
	for _, event := range []string{"session.started", "session.paused", "session.resumed", "session.stopped"} {
		if !slices.ContainsFunc(manifest.GetCapabilities(), func(capability *pluginv1.CapabilityDescriptor) bool {
			return slices.Contains(capability.GetSubscriptions(), event)
		}) {
			t.Errorf("missing subscription to %s", event)
		}
	}
	if len(manifest.SupportedPlatforms) != 3 {
		t.Fatal("missing release platform")
	}
	for _, schema := range manifest.GlobalConfigSchema {
		if !strings.Contains(schema.JsonSchema, "episodes_ahead") {
			t.Fatal("missing configuration")
		}
		var settings struct {
			Properties map[string]any `json:"properties"`
		}
		if err := json.Unmarshal([]byte(schema.JsonSchema), &settings); err != nil {
			t.Fatal(err)
		}
		if _, exists := settings.Properties["silo_url"]; exists {
			t.Fatal("Silo URL still exposed in settings")
		}
		var mode, count *pluginv1.AdminFormField
		for _, field := range schema.GetAdminForm().GetFields() {
			switch field.Key {
			case "silo_url":
				t.Fatal("Silo URL still exposed in form")
			case "prefetch_mode":
				mode = field
			case "episodes_ahead":
				count = field
			}
		}
		options := mode.GetOptions()
		if mode.GetControl() != pluginv1.AdminFormControl_ADMIN_FORM_CONTROL_SELECT ||
			mode.GetDefaultValue().GetStringValue() != "episodes_ahead" || len(options) != 2 ||
			options[0].GetValue() != "episodes_ahead" || options[1].GetValue() != "next_season" {
			t.Fatalf("incorrect prefetch mode field: %v", mode)
		}
		conditions := count.GetShowWhen()
		if len(conditions) != 1 || conditions[0].GetField() != "prefetch_mode" ||
			len(conditions[0].GetEquals()) != 1 || conditions[0].GetEquals()[0] != "episodes_ahead" {
			t.Fatalf("episode count visibility is incorrect: %v", conditions)
		}
	}
	var searches atomic.Int32
	var seasonSearches atomic.Int32
	var position atomic.Int64
	var episodeNumber atomic.Int64
	var active atomic.Bool
	position.Store(99)
	episodeNumber.Store(1)
	active.Store(true)
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasPrefix(r.URL.Path, "/api/v2/") {
			if r.Header.Get("Authorization") != "Bearer silo-key" {
				t.Error("Silo auth missing")
			}
			if !active.Load() {
				w.Write([]byte(`{"items":[],"page":{}}`))
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"items": []map[string]any{{"session_id": "play-1", "user_id": "10", "username": "Viewer", "media_type": "episode", "series_title": "Example", "season_number": 1, "episode_number": episodeNumber.Load(), "file_duration": 1000, "position_seconds": position.Load()}}, "page": map[string]any{}})
			return
		}
		if r.Header.Get("X-Api-Key") != "sonarr-key" {
			t.Error("Sonarr auth missing")
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v3/system/status":
			w.Write([]byte(`{"version":"4"}`))
		case "GET /api/v3/series":
			w.Write([]byte(`[{"id":1,"title":"Example","monitored":true}]`))
		case "GET /api/v3/episode":
			w.Write([]byte(`[
				{"id":1,"seasonNumber":1,"episodeNumber":1,"hasFile":true},
				{"id":2,"seasonNumber":1,"episodeNumber":2,"airDateUtc":"2020-01-01T00:00:00Z"},
				{"id":3,"seasonNumber":2,"episodeNumber":1,"airDateUtc":"2020-01-01T00:00:00Z"}
			]`))
		case "PUT /api/v3/episode/monitor":
			w.Write([]byte(`[]`))
		case "GET /api/v3/queue":
			w.Write([]byte(`{"records":[]}`))
		case "POST /api/v3/command":
			var command struct {
				Name         string `json:"name"`
				EpisodeIDs   []int  `json:"episodeIds"`
				SeriesID     int    `json:"seriesId"`
				SeasonNumber int    `json:"seasonNumber"`
			}
			if err := json.NewDecoder(r.Body).Decode(&command); err != nil {
				t.Errorf("invalid command: %v", err)
			}
			switch command.Name {
			case "EpisodeSearch":
				searches.Add(1)
			case "SeasonSearch":
				if command.SeriesID != 1 || command.SeasonNumber != 2 || len(command.EpisodeIDs) != 0 {
					t.Errorf("wrong season search: %+v", command)
				}
				seasonSearches.Add(1)
			default:
				t.Errorf("unexpected command: %+v", command)
			}
			w.WriteHeader(201)
			w.Write([]byte(`{"id":1}`))
		default:
			t.Errorf("unexpected call %s %s", r.Method, r.URL)
			w.WriteHeader(404)
		}
	}))
	defer backend.Close()
	cfg := map[string]any{"enabled": true, "silo_api_key": "silo-key", "sonarr_url": backend.URL, "sonarr_api_key": "sonarr-key", "episodes_ahead": float64(2)}
	if err = configsdk.ValidateManifestGlobalValue(&manifest, "prefetch", cfg); err != nil {
		t.Fatal(err)
	}
	value, _ := structpb.NewStruct(cfg)
	client := plugin.NewClient(&plugin.ClientConfig{
		HandshakeConfig: runtimesdk.HandshakeConfig(), Plugins: runtimesdk.DefaultPluginSet(runtimesdk.CapabilityServers{}),
		Cmd: exec.Command(binary), AllowedProtocols: []plugin.Protocol{plugin.ProtocolGRPC}, Logger: hclog.NewNullLogger(),
	})
	defer client.Kill()
	rpc, err := client.Client()
	if err != nil {
		t.Fatal(err)
	}
	dispensed, err := rpc.Dispense(runtimesdk.PluginSetName)
	if err != nil {
		t.Fatal(err)
	}
	sdk := dispensed.(*runtimesdk.Client)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	host := &testRuntimeHost{address: backend.URL}
	broker := sdk.Broker()
	streamID := broker.NextId()
	go broker.AcceptAndServe(streamID, func(opts []grpc.ServerOption) *grpc.Server {
		server := grpc.NewServer(opts...)
		pluginv1.RegisterRuntimeHostServer(server, host)
		return server
	})
	if _, err = sdk.Runtime().BindHostBroker(ctx, &pluginv1.BindHostBrokerRequest{BrokerId: streamID}); err != nil {
		t.Fatal(err)
	}
	// A new installation starts without any settings and can render diagnostics.
	if _, err = sdk.Runtime().Configure(ctx, &pluginv1.ConfigureRequest{}); err != nil {
		t.Fatal(err)
	}
	if _, err = sdk.Runtime().Configure(ctx, &pluginv1.ConfigureRequest{Config: []*pluginv1.ConfigEntry{{Key: "prefetch", Value: value}}}); err != nil {
		t.Fatal(err)
	}
	// Start and stop below 10%, then resume. The server sends no event
	// when later playback crosses the threshold.
	for _, event := range []string{"session.started", "session.stopped", "session.resumed"} {
		active.Store(event != "session.stopped")
		if _, err = sdk.EventConsumer().HandleEvent(ctx, &pluginv1.HandleEventRequest{EventName: event}); err != nil {
			t.Fatal(err)
		}
		if searches.Load() != 0 {
			t.Fatal("searched before the progress threshold")
		}
	}
	position.Store(100)
	for deadline := time.Now().Add(15 * time.Second); searches.Load() == 0 && time.Now().Before(deadline); {
		time.Sleep(25 * time.Millisecond)
	}
	if searches.Load() != 1 {
		t.Fatalf("wanted one search after the progress recheck, got %d", searches.Load())
	}
	for i := 0; i < 2; i++ {
		if _, err = sdk.EventConsumer().HandleEvent(ctx, &pluginv1.HandleEventRequest{EventName: "playback_sessions_changed", EventId: "event-1"}); err != nil {
			t.Fatal(err)
		}
	}
	if searches.Load() != 1 {
		t.Fatalf("wanted one search through real RPC, got %d", searches.Load())
	}
	cfg["prefetch_mode"] = "next_season"
	delete(cfg, "episodes_ahead")
	if err = configsdk.ValidateManifestGlobalValue(&manifest, "prefetch", cfg); err != nil {
		t.Fatal(err)
	}
	value, err = structpb.NewStruct(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = sdk.Runtime().Configure(ctx, &pluginv1.ConfigureRequest{Config: []*pluginv1.ConfigEntry{{Key: "prefetch", Value: value}}}); err != nil {
		t.Fatal(err)
	}
	event := &pluginv1.HandleEventRequest{EventName: "playback_sessions_changed"}
	if _, err = sdk.EventConsumer().HandleEvent(ctx, event); err != nil {
		t.Fatal(err)
	}
	if seasonSearches.Load() != 0 || searches.Load() != 1 {
		t.Fatal("season mode searched before the finale")
	}
	episodeNumber.Store(2)
	for i := 0; i < 2; i++ {
		if _, err = sdk.EventConsumer().HandleEvent(ctx, event); err != nil {
			t.Fatal(err)
		}
	}
	if seasonSearches.Load() != 1 || searches.Load() != 1 {
		t.Fatalf("finale submitted %d season searches and %d total episode searches", seasonSearches.Load(), searches.Load())
	}
	response, err := sdk.HttpRoutes().Handle(ctx, &pluginv1.HandleHTTPRequest{Method: "GET", Path: "/status"})
	if err != nil || response.GetStatusCode() != 200 {
		t.Fatalf("status route failed: %v", err)
	}
	if strings.Contains(string(response.Body), "silo-key") || strings.Contains(string(response.Body), "sonarr-key") {
		t.Fatal("status leaked credentials")
	}
	if !strings.Contains(string(response.Body), "next season search submitted (season 2)") {
		t.Fatal("status does not show the searched season")
	}
	response, err = sdk.HttpRoutes().Handle(ctx, &pluginv1.HandleHTTPRequest{Method: "GET", Path: "/check"})
	if err != nil || !strings.Contains(string(response.GetBody()), "Connected") {
		t.Fatalf("discovered connection check failed: %v", err)
	}
	if host.calls.Load() < 3 {
		t.Fatal("playback events and connection checks did not use host discovery")
	}
	var source map[string]any
	if json.Unmarshal(manifestJSON, &source) != nil {
		t.Fatal("invalid source manifest")
	}
}
