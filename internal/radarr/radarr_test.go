package radarr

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

// fakeRadarr serves canned responses and records write requests.
type fakeRadarr struct {
	t        *testing.T
	requests []string // "METHOD path?query"
	bodies   map[string]map[string]any
}

const moviesJSON = `[
  {"id": 1, "title": "Nosferatu", "sortTitle": "nosferatu", "year": 1922, "tmdbId": 653, "monitored": true, "hasFile": true, "isAvailable": true,
   "sizeOnDisk": 5368709120, "added": "2024-01-01T00:00:00Z", "qualityProfileId": 4, "tags": [2],
   "movieFile": {"relativePath": "Nosferatu (1922).mkv", "size": 5368709120, "quality": {"quality": {"name": "Bluray-1080p"}}}},
  {"id": 2, "title": "The Lost World", "sortTitle": "lost world", "year": 1925, "tmdbId": 2, "monitored": true, "hasFile": false, "isAvailable": true, "added": "2024-05-01T00:00:00Z"},
  {"id": 3, "title": "The Cabinet of Dr. Caligari", "sortTitle": "cabinet of dr caligari", "year": 1920, "tmdbId": 3, "monitored": false, "hasFile": false, "isAvailable": true, "added": "2023-01-01T00:00:00Z"},
  {"id": 4, "title": "Future Film", "sortTitle": "future film", "year": 2027, "tmdbId": 1, "monitored": true, "isAvailable": false, "statistics": {"movieFileCount": 0}}
]`

func (f *fakeRadarr) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Api-Key") != "key" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/api/v3")
	f.requests = append(f.requests, r.Method+" "+path+"?"+r.URL.RawQuery)
	if r.Body != nil && r.Method != http.MethodGet {
		data, _ := io.ReadAll(r.Body)
		if len(data) > 0 {
			var body map[string]any
			if err := json.Unmarshal(data, &body); err != nil {
				f.t.Errorf("invalid body: %s", data)
			}
			f.bodies[r.Method+" "+path] = body
		}
	}

	write := func(s string) { _, _ = io.WriteString(w, s) }
	switch {
	case path == "/system/status":
		write(`{"version": "5.14.0"}`)
	case path == "/health":
		write(`[{"type": "warning", "source": "IndexerCheck", "message": "No indexers available"}]`)
	case path == "/movie/lookup":
		write(`[{"title": "Nosferatu", "year": 1922, "tmdbId": 653, "id": 1, "genres": ["a","b","c","d"]},
		        {"title": "A Trip to the Moon", "year": 1902, "tmdbId": 775, "overview": "` + strings.Repeat("x", 300) + `"}]`)
	case path == "/movie/lookup/tmdb":
		if r.URL.Query().Get("tmdbId") == "999" {
			w.WriteHeader(http.StatusNotFound)
			write(`{"message": "NotFound"}`)
			return
		}
		write(`{"title": "A Trip to the Moon", "year": 1902, "tmdbId": 775, "images": []}`)
	case path == "/movie" && r.Method == http.MethodGet:
		switch r.URL.Query().Get("tmdbId") {
		case "":
			write(moviesJSON)
		case "653":
			write(`[{"id": 1, "title": "Nosferatu", "year": 1922, "tmdbId": 653}]`)
		default:
			write(`[]`)
		}
	case path == "/movie" && r.Method == http.MethodPost:
		write(`{"id": 10, "title": "A Trip to the Moon", "year": 1902, "tmdbId": 775, "monitored": true, "path": "/movies/A Trip to the Moon (1902)"}`)
	case path == "/movie/1" && r.Method == http.MethodGet:
		var movies []map[string]any
		_ = json.Unmarshal([]byte(moviesJSON), &movies)
		b, _ := json.Marshal(movies[0])
		_, _ = w.Write(b)
	case path == "/movie/1" && r.Method == http.MethodPut:
		write(`{"id": 1, "title": "Nosferatu", "year": 1922, "tmdbId": 653, "monitored": false, "hasFile": true}`)
	case path == "/movie/1" && r.Method == http.MethodDelete:
	case strings.HasPrefix(path, "/movie/"):
		w.WriteHeader(http.StatusNotFound)
		write(`{"message": "NotFound"}`)
	case path == "/qualityprofile":
		write(`[{"id": 1, "name": "Any"}, {"id": 4, "name": "HD-1080p"}]`)
	case path == "/rootfolder":
		write(`[{"path": "/movies/", "freeSpace": 107374182400, "accessible": true}]`)
	case path == "/tag":
		write(`[{"id": 2, "label": "kids"}]`)
	case path == "/queue":
		write(`{"totalRecords": 1, "records": [{"movieId": 1, "movie": {"title": "Nosferatu", "year": 1922}, "title": "Nosferatu.1922.1080p",
		  "status": "downloading", "trackedDownloadStatus": "warning", "trackedDownloadState": "downloading",
		  "size": 1000, "sizeleft": 250, "timeleft": "00:10:00", "quality": {"quality": {"name": "Bluray-1080p"}},
		  "statusMessages": [{"title": "x", "messages": ["Slow download"]}]}]}`)
	case path == "/calendar":
		write(`[{"id": 4, "title": "Future Film", "year": 2027, "monitored": true, "digitalRelease": "2027-03-01T00:00:00Z", "inCinemas": "2026-12-20T00:00:00Z"}]`)
	case path == "/command":
		write(`{"id": 55, "name": "MoviesSearch", "status": "queued"}`)
	default:
		f.t.Errorf("unexpected request %s %s", r.Method, r.URL)
		w.WriteHeader(http.StatusNotFound)
	}
}

func setup(t *testing.T) (*registry.Registry, *fakeRadarr) {
	t.Helper()
	fake := &fakeRadarr{t: t, bodies: map[string]map[string]any{}}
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

func TestStatus(t *testing.T) {
	reg, _ := setup(t)
	got := asJSON(call(t, reg, registry.Read, "status", ``))
	if got != `{"health":["warning: No indexers available"],"version":"5.14.0"}` {
		t.Errorf("status = %s", got)
	}
}

func TestLookup(t *testing.T) {
	reg, fake := setup(t)
	res := call(t, reg, registry.Read, "lookup", `{"term": "nosferatu"}`)
	items := res["items"].([]any)
	first, second := items[0].(map[string]any), items[1].(map[string]any)
	if first["in_library"] != true || first["id"] != float64(1) || len(first["genres"].([]any)) != 3 {
		t.Errorf("first = %v", first)
	}
	if second["in_library"] != false || len([]rune(second["overview"].(string))) != 161 {
		t.Errorf("second = %v", second)
	}
	if fake.requests[0] != "GET /movie/lookup?term=nosferatu" {
		t.Errorf("request = %s", fake.requests[0])
	}
}

func TestLibrary(t *testing.T) {
	reg, _ := setup(t)
	titles := func(res map[string]any) string {
		var out []string
		for _, it := range res["items"].([]any) {
			out = append(out, it.(map[string]any)["title"].(string))
		}
		return strings.Join(out, ",")
	}
	tests := []struct{ args, want string }{
		{`{}`, "The Cabinet of Dr. Caligari,Future Film,The Lost World,Nosferatu"},
		{`{"filter": "THE"}`, "The Cabinet of Dr. Caligari,The Lost World"},
		{`{"status": "missing"}`, "The Lost World"},
		{`{"status": "downloaded"}`, "Nosferatu"},
		{`{"status": "unmonitored"}`, "The Cabinet of Dr. Caligari"},
		{`{"status": "upcoming"}`, "Future Film"},
		{`{"sort": "year", "limit": 2}`, "Future Film,The Lost World"},
		{`{"sort": "added", "offset": 3}`, "Future Film"},
	}
	for _, tt := range tests {
		if got := titles(call(t, reg, registry.Read, "library", tt.args)); got != tt.want {
			t.Errorf("library %s = %s, want %s", tt.args, got, tt.want)
		}
	}

	res := call(t, reg, registry.Read, "library", `{"limit": 1}`)
	if res["total"] != float64(4) || res["next_offset"] != float64(1) {
		t.Errorf("pagination = %v", res)
	}
	nosferatu := call(t, reg, registry.Read, "library", `{"filter": "nosferatu", "limit": 1}`)["items"].([]any)[0].(map[string]any)
	if nosferatu["size_gb"] != float64(5) || nosferatu["quality"] != "Bluray-1080p" || nosferatu["has_file"] != true {
		t.Errorf("nosferatu = %v", nosferatu)
	}
}

func TestMovie(t *testing.T) {
	reg, _ := setup(t)
	d := call(t, reg, registry.Read, "movie", `{"id": 1}`)
	if d["quality_profile"] != "HD-1080p" || asJSON(d["tags"]) != `["kids"]` {
		t.Errorf("detail = %v", d)
	}
	if file := d["file"].(map[string]any); file["quality"] != "Bluray-1080p" {
		t.Errorf("file = %v", file)
	}
	if q := d["queue"].([]any); len(q) != 1 || q[0].(map[string]any)["progress_pct"] != float64(75) {
		t.Errorf("queue = %v", q)
	}

	if err := callErr(t, reg, registry.Read, "movie", `{}`); !strings.Contains(err, `pass either "id" or "tmdb_id"`) || !strings.Contains(err, "usage: query radarr movie") {
		t.Errorf("err = %s", err)
	}
	if err := callErr(t, reg, registry.Read, "movie", `{"id": 99}`); !strings.Contains(err, "no movie with id 99") {
		t.Errorf("err = %s", err)
	}
	if err := callErr(t, reg, registry.Read, "movie", `{"tmdb_id": 5}`); !strings.Contains(err, "not in the library") {
		t.Errorf("err = %s", err)
	}
}

func TestQueue(t *testing.T) {
	reg, _ := setup(t)
	res := call(t, reg, registry.Read, "queue", `{}`)
	row := res["items"].([]any)[0].(map[string]any)
	if row["movie"] != "Nosferatu (1922)" || row["health"] != "warning" || asJSON(row["messages"]) != `["Slow download"]` {
		t.Errorf("row = %v", row)
	}
}

func TestCalendar(t *testing.T) {
	now = func() time.Time { return time.Date(2026, 12, 6, 15, 0, 0, 0, time.UTC) }
	t.Cleanup(func() { now = time.Now })
	reg, fake := setup(t)
	res := call(t, reg, registry.Read, "calendar", `{"days": 7}`)
	if res["start"] != "2026-12-06" || res["end"] != "2026-12-13" {
		t.Errorf("range = %v", res)
	}
	item := res["items"].([]any)[0].(map[string]any)
	if item["in_cinemas"] != "2026-12-20" || item["digital_release"] != "2027-03-01" {
		t.Errorf("item = %v", item)
	}
	if !strings.Contains(fake.requests[0], "start=2026-12-06") || !strings.Contains(fake.requests[0], "unmonitored=false") {
		t.Errorf("request = %s", fake.requests[0])
	}
	if err := callErr(t, reg, registry.Read, "calendar", `{"start": "tomorrow"}`); !strings.Contains(err, "must be a date") {
		t.Errorf("err = %s", err)
	}
}

func TestOptions(t *testing.T) {
	reg, _ := setup(t)
	got := asJSON(call(t, reg, registry.Read, "options", ``))
	want := `{"minimum_availability":["announced","inCinemas","released"],"quality_profiles":["Any","HD-1080p"],"root_folders":[{"free_gb":100,"path":"/movies/"}],"tags":["kids"]}`
	if got != want {
		t.Errorf("options = %s", got)
	}
}

func TestAdd(t *testing.T) {
	reg, fake := setup(t)
	res := call(t, reg, registry.Write, "add", `{"tmdb_id": 775, "quality_profile": "hd-1080p", "tags": ["Kids"], "search": false}`)
	if res["quality_profile"] != "HD-1080p" || res["searching"] != false || res["path"] != "/movies/A Trip to the Moon (1902)" {
		t.Errorf("result = %v", res)
	}
	body := fake.bodies["POST /movie"]
	if body["qualityProfileId"] != float64(4) || body["rootFolderPath"] != "/movies/" || body["title"] != "A Trip to the Moon" ||
		body["minimumAvailability"] != "released" || asJSON(body["tags"]) != "[2]" ||
		asJSON(body["addOptions"]) != `{"monitor":"movieOnly","searchForMovie":false}` {
		t.Errorf("body = %v", body)
	}
}

func TestAddErrors(t *testing.T) {
	reg, _ := setup(t)
	tests := []struct{ args, want string }{
		{`{"tmdb_id": 653}`, "Nosferatu (1922) is already in the library with id 1"},
		{`{"tmdb_id": 999}`, "no movie found with tmdb_id 999"},
		{`{"tmdb_id": 775, "quality_profile": "4K"}`, `unknown quality_profile "4K". Available: Any, HD-1080p`},
		{`{"tmdb_id": 775, "root_folder": "/films"}`, `unknown root_folder "/films". Available: /movies/`},
		{`{"tmdb_id": 775, "tags": ["adults"]}`, `unknown tag "adults". Available: kids`},
	}
	for _, tt := range tests {
		if err := callErr(t, reg, registry.Write, "add", tt.args); !strings.Contains(err, tt.want) {
			t.Errorf("add %s: err = %s, want %q", tt.args, err, tt.want)
		}
	}
}

func TestRemove(t *testing.T) {
	reg, fake := setup(t)
	res := call(t, reg, registry.Write, "remove", `{"id": 1, "delete_files": true}`)
	if res["files_deleted"] != true || res["removed"].(map[string]any)["title"] != "Nosferatu" {
		t.Errorf("result = %v", res)
	}
	last := fake.requests[len(fake.requests)-1]
	if last != "DELETE /movie/1?addImportExclusion=false&deleteFiles=true" {
		t.Errorf("request = %s", last)
	}
}

func TestSearchAndMonitor(t *testing.T) {
	reg, fake := setup(t)
	res := call(t, reg, registry.Write, "search", `{"ids": [1, 2]}`)
	if res["command_id"] != float64(55) {
		t.Errorf("search = %v", res)
	}
	if body := fake.bodies["POST /command"]; asJSON(body) != `{"movieIds":[1,2],"name":"MoviesSearch"}` {
		t.Errorf("command body = %v", body)
	}
	if err := callErr(t, reg, registry.Write, "search", `{"ids": []}`); !strings.Contains(err, "at least one id") {
		t.Errorf("err = %s", err)
	}

	res = call(t, reg, registry.Write, "monitor", `{"id": 1, "monitored": false}`)
	if res["monitored"] != false {
		t.Errorf("monitor = %v", res)
	}
	body := fake.bodies["PUT /movie/1"]
	if body["monitored"] != false || body["title"] != "Nosferatu" || body["qualityProfileId"] != float64(4) {
		t.Errorf("put body = %v", body)
	}
}

func TestReadOnly(t *testing.T) {
	svc := NewService(&config.Service{URL: "http://radarr", APIKey: "key", ReadOnly: true, Timeout: time.Second}, "test")
	reg := registry.New(svc)
	_, err := reg.Dispatch(context.Background(), registry.Write, Name, "add", json.RawMessage(`{"tmdb_id": 1}`))
	if err == nil || !strings.Contains(err.Error(), "read-only") {
		t.Errorf("err = %v", err)
	}
}
