package prowlarr

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Angelmmiguel/arr4agents/internal/config"
	"github.com/Angelmmiguel/arr4agents/internal/registry"
)

// fakeProwlarr serves canned responses and records write requests.
type fakeProwlarr struct {
	t        *testing.T
	requests []string // "METHOD path?query"
	bodies   map[string][]any
}

const indexersJSON = `[
  {"id": 2, "name": "Example Usenet", "enable": false, "protocol": "usenet", "privacy": "private", "priority": 10, "tags": [],
   "status": {"disabledTill": "2026-12-08T00:00:00Z", "mostRecentFailure": "2026-12-07T10:00:00Z"}},
  {"id": 1, "name": "Internet Archive", "enable": true, "protocol": "torrent", "privacy": "public", "priority": 25, "tags": [4], "fields": [{"name": "x"}]},
  {"id": 3, "name": "Broken Tracker", "enable": true, "protocol": "torrent", "privacy": "public", "priority": 25}
]`

func (f *fakeProwlarr) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Api-Key") != "key" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/api/v1")
	f.requests = append(f.requests, r.Method+" "+path+"?"+r.URL.RawQuery)
	var body map[string]any
	if r.Method != http.MethodGet {
		data, _ := io.ReadAll(r.Body)
		if len(data) > 0 {
			if err := json.Unmarshal(data, &body); err != nil {
				f.t.Errorf("invalid body: %s", data)
			}
			f.bodies[r.Method+" "+path] = append(f.bodies[r.Method+" "+path], body)
		}
	}

	write := func(s string) { _, _ = io.WriteString(w, s) }
	switch {
	case path == "/system/status":
		write(`{"version": "3.1.0"}`)
	case path == "/health":
		write(`[]`)
	case path == "/indexer" && r.Method == http.MethodGet:
		write(indexersJSON)
	case path == "/indexer/1" && r.Method == http.MethodGet:
		write(`{"id": 1, "name": "Internet Archive", "enable": true, "priority": 25, "fields": [{"name": "x"}]}`)
	case path == "/indexer/1" && r.Method == http.MethodPut:
		write(`{"id": 1, "name": "Internet Archive", "enable": false}`)
	case strings.HasPrefix(path, "/indexer/") && r.Method == http.MethodGet:
		w.WriteHeader(http.StatusNotFound)
		write(`{"message": "NotFound"}`)
	case path == "/indexer/test":
		if body["name"] == "Broken Tracker" {
			w.WriteHeader(http.StatusBadRequest)
			write(`[{"propertyName": "", "errorMessage": "Unable to connect to indexer"}]`)
			return
		}
	case path == "/indexerstats":
		write(`{"indexers": [{"indexerId": 1, "indexerName": "Internet Archive", "averageResponseTime": 900, "numberOfQueries": 12, "numberOfGrabs": 2, "numberOfFailedQueries": 1}]}`)
	case path == "/applications":
		write(`[{"id": 1, "name": "Radarr", "implementation": "Radarr", "syncLevel": "fullSync", "tags": [4], "fields": []}]`)
	case path == "/tag":
		write(`[{"id": 4, "label": "public"}]`)
	case path == "/search" && r.Method == http.MethodGet:
		write(`[
		  {"guid": "g1", "indexerId": 1, "indexer": "Internet Archive", "title": "Nosferatu (1922)", "size": 1073741824, "age": 7, "ageHours": 168, "seeders": 3, "leechers": 1, "protocol": "torrent",
		   "categories": [{"id": 2000, "name": "Movies"}, {"id": 100001, "name": ""}, {"id": 2000, "name": "Movies"}]},
		  {"guid": "g2", "indexerId": 1, "indexer": "Internet Archive", "title": "Nosferatu (1922) restored", "size": 5368709120, "age": 30, "ageHours": 720, "seeders": 9, "protocol": "torrent"},
		  {"guid": "g3", "indexerId": 2, "indexer": "Example Usenet", "title": "Nosferatu.1922.720p", "size": 2147483648, "age": 1, "ageHours": 24, "grabs": 5, "protocol": "usenet"}
		]`)
	case path == "/search" && r.Method == http.MethodPost:
		if body["guid"] == "old" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		write(`{"title": "Nosferatu (1922)"}`)
	case path == "/command":
		write(`{"id": 7, "name": "ApplicationIndexerSync", "status": "queued"}`)
	default:
		f.t.Errorf("unexpected request %s %s", r.Method, r.URL)
		w.WriteHeader(http.StatusNotFound)
	}
}

func setup(t *testing.T) (*registry.Registry, *fakeProwlarr) {
	t.Helper()
	fake := &fakeProwlarr{t: t, bodies: map[string][]any{}}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	svc := NewService(&config.Service{URL: srv.URL, APIKey: "key", Timeout: 5 * time.Second}, "test")
	return registry.New(svc), fake
}

func call(t *testing.T, reg *registry.Registry, kind registry.Kind, action, args string) map[string]any {
	t.Helper()
	out, err := reg.Dispatch(context.Background(), kind, Name, action, json.RawMessage(args))
	if err != nil {
		t.Fatalf("%s: %v", action, err)
	}
	b, _ := json.Marshal(out)
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("%s: result is not an object: %s", action, b)
	}
	return m
}

func callErr(t *testing.T, reg *registry.Registry, kind registry.Kind, action, args string) string {
	t.Helper()
	_, err := reg.Dispatch(context.Background(), kind, Name, action, json.RawMessage(args))
	if err == nil {
		t.Fatalf("%s: expected error", action)
	}
	return err.Error()
}

func asJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func field(res map[string]any, key string) string {
	var out []string
	for _, it := range res["items"].([]any) {
		out = append(out, asJSON(it.(map[string]any)[key]))
	}
	return strings.Join(out, ",")
}

func TestIndexers(t *testing.T) {
	reg, _ := setup(t)
	res := call(t, reg, registry.Read, "indexers", ``)
	if field(res, "name") != `"Broken Tracker","Example Usenet","Internet Archive"` {
		t.Errorf("indexers = %v", res)
	}
	items := res["items"].([]any)
	usenet, archive := items[1].(map[string]any), items[2].(map[string]any)
	if usenet["enabled"] != false || usenet["failing_until"] != "2026-12-08T00:00:00Z" {
		t.Errorf("usenet = %v", usenet)
	}
	if asJSON(archive["tags"]) != `["public"]` || archive["privacy"] != "public" {
		t.Errorf("archive = %v", archive)
	}
}

func TestStatsAndApplications(t *testing.T) {
	reg, _ := setup(t)
	if got := asJSON(call(t, reg, registry.Read, "stats", ``)); got != `{"items":[{"avg_response_ms":900,"failed_grabs":0,"failed_queries":1,"grabs":2,"id":1,"name":"Internet Archive","queries":12}]}` {
		t.Errorf("stats = %s", got)
	}
	if got := asJSON(call(t, reg, registry.Read, "applications", ``)); got != `{"items":[{"id":1,"implementation":"Radarr","name":"Radarr","sync_level":"fullSync","tags":["public"]}]}` {
		t.Errorf("applications = %s", got)
	}
}

func TestTest(t *testing.T) {
	reg, fake := setup(t)
	res := call(t, reg, registry.Read, "test", ``)
	if res["tested"] != float64(2) || res["failed"] != float64(1) {
		t.Errorf("test = %v", res)
	}
	broken := res["items"].([]any)[1].(map[string]any)
	if broken["ok"] != false || !strings.Contains(broken["error"].(string), "Unable to connect to indexer") {
		t.Errorf("broken = %v", broken)
	}
	// The full indexer resource is sent back for the test.
	if first := fake.bodies["POST /indexer/test"][0].(map[string]any); first["fields"] == nil {
		t.Errorf("test body = %v", first)
	}

	res = call(t, reg, registry.Read, "test", `{"ids": [2]}`)
	if res["tested"] != float64(1) || field(res, "name") != `"Example Usenet"` {
		t.Errorf("test ids = %v", res)
	}
	if err := callErr(t, reg, registry.Read, "test", `{"ids": [9]}`); !strings.Contains(err, "no indexer with id 9") {
		t.Errorf("err = %s", err)
	}
}

func TestSearch(t *testing.T) {
	reg, fake := setup(t)
	res := call(t, reg, registry.Read, "search", `{"term": "nosferatu 1922", "type": "movie", "categories": [2000, 2040], "indexer_ids": [1]}`)
	if field(res, "guid") != `"g2","g1","g3"` {
		t.Errorf("default sort = %s", field(res, "guid"))
	}
	if req := fake.requests[0]; req != "GET /search?categories=2000&categories=2040&indexerIds=1&query=nosferatu+1922&type=movie" {
		t.Errorf("request = %s", req)
	}
	first := call(t, reg, registry.Read, "search", `{"term": "nosferatu", "sort": "age"}`)["items"].([]any)
	if g := first[0].(map[string]any); g["guid"] != "g3" || g["grabs"] != float64(5) || g["seeders"] != nil {
		t.Errorf("newest = %v", g)
	}
	if g := first[1].(map[string]any); asJSON(g["categories"]) != `["Movies"]` || g["size_gb"] != float64(1) || g["age_days"] != float64(7) {
		t.Errorf("categories = %v", g)
	}
	if got := field(call(t, reg, registry.Read, "search", `{"term": "nosferatu", "sort": "size", "limit": 1}`), "guid"); got != `"g2"` {
		t.Errorf("size sort = %s", got)
	}
}

func TestGrab(t *testing.T) {
	reg, fake := setup(t)
	res := call(t, reg, registry.Write, "grab", `{"guid": "g1", "indexer_id": 1}`)
	if res["grabbed"] != "Nosferatu (1922)" {
		t.Errorf("grab = %v", res)
	}
	if got := asJSON(fake.bodies["POST /search"]); got != `[{"guid":"g1","indexerId":1}]` {
		t.Errorf("grab body = %s", got)
	}
	if err := callErr(t, reg, registry.Write, "grab", `{"guid": "old", "indexer_id": 1}`); !strings.Contains(err, "Search again") {
		t.Errorf("err = %s", err)
	}
}

func TestEnableAndSync(t *testing.T) {
	reg, fake := setup(t)
	res := call(t, reg, registry.Write, "enable", `{"id": 1, "enabled": false}`)
	if res["enabled"] != false || res["name"] != "Internet Archive" {
		t.Errorf("enable = %v", res)
	}
	if body := fake.bodies["PUT /indexer/1"][0].(map[string]any); body["enable"] != false || body["fields"] == nil || body["priority"] != float64(25) {
		t.Errorf("put body = %v", body)
	}
	if err := callErr(t, reg, registry.Write, "enable", `{"id": 9, "enabled": true}`); !strings.Contains(err, "no indexer with id 9") {
		t.Errorf("err = %s", err)
	}

	if res := call(t, reg, registry.Write, "sync", ``); res["command_id"] != float64(7) {
		t.Errorf("sync = %v", res)
	}
	if got := asJSON(fake.bodies["POST /command"]); got != `[{"name":"ApplicationIndexerSync"}]` {
		t.Errorf("command = %s", got)
	}
}

func TestReadOnly(t *testing.T) {
	svc := NewService(&config.Service{URL: "http://prowlarr", APIKey: "key", ReadOnly: true, Timeout: time.Second}, "test")
	_, err := registry.New(svc).Dispatch(context.Background(), registry.Write, Name, "grab", json.RawMessage(`{"guid": "g", "indexer_id": 1}`))
	if err == nil || !strings.Contains(err.Error(), "read-only") {
		t.Errorf("err = %v", err)
	}
}
