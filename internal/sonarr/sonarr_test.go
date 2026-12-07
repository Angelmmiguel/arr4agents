package sonarr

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

// fakeSonarr serves canned responses and records write requests.
type fakeSonarr struct {
	t        *testing.T
	requests []string // "METHOD path?query"
	bodies   map[string][]any
}

const seriesJSON = `[
  {"id": 1, "title": "Sample Series", "sortTitle": "sample series", "year": 1990, "tvdbId": 100, "status": "ended", "monitored": true,
   "qualityProfileId": 4, "tags": [2], "added": "2024-01-01T00:00:00Z", "seriesType": "standard",
   "seasons": [{"seasonNumber": 0, "monitored": false}, {"seasonNumber": 1, "monitored": true, "statistics": {"episodeFileCount": 8, "episodeCount": 8, "totalEpisodeCount": 8, "sizeOnDisk": 2147483648}},
               {"seasonNumber": 2, "monitored": true, "statistics": {"episodeFileCount": 2, "episodeCount": 22, "totalEpisodeCount": 22}}],
   "statistics": {"seasonCount": 2, "episodeFileCount": 10, "episodeCount": 30, "totalEpisodeCount": 33, "sizeOnDisk": 3221225472}},
  {"id": 2, "title": "Old Western", "sortTitle": "old western", "year": 1949, "tvdbId": 200, "status": "ended", "monitored": false, "added": "2024-02-01T00:00:00Z",
   "statistics": {"seasonCount": 5, "episodeFileCount": 0, "episodeCount": 0, "totalEpisodeCount": 221}},
  {"id": 3, "title": "Future Show", "sortTitle": "future show", "year": 2027, "tvdbId": 1, "status": "continuing", "monitored": true, "added": "2025-01-01T00:00:00Z",
   "statistics": {"seasonCount": 1, "episodeFileCount": 0, "episodeCount": 0, "totalEpisodeCount": 10}}
]`

const episodesJSON = `[
  {"id": 12, "seriesId": 1, "seasonNumber": 2, "episodeNumber": 1, "title": "Second Episode", "airDateUtc": "1990-09-30T00:00:00Z", "monitored": true, "hasFile": false},
  {"id": 11, "seriesId": 1, "seasonNumber": 1, "episodeNumber": 1, "title": "Pilot", "airDateUtc": "1990-04-09T00:00:00Z", "monitored": true, "hasFile": true,
   "episodeFile": {"size": 268435456, "quality": {"quality": {"name": "DVD"}}}},
  {"id": 13, "seriesId": 1, "seasonNumber": 2, "episodeNumber": 2, "title": "Third Episode", "airDateUtc": "1990-10-06T00:00:00Z", "monitored": false, "hasFile": false},
  {"id": 14, "seriesId": 1, "seasonNumber": 3, "episodeNumber": 1, "title": "Unaired", "airDateUtc": "2030-01-01T00:00:00Z", "monitored": true, "hasFile": false}
]`

func (f *fakeSonarr) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Api-Key") != "key" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/api/v3")
	f.requests = append(f.requests, r.Method+" "+path+"?"+r.URL.RawQuery)
	if r.Method != http.MethodGet {
		data, _ := io.ReadAll(r.Body)
		if len(data) > 0 {
			var body any
			if err := json.Unmarshal(data, &body); err != nil {
				f.t.Errorf("invalid body: %s", data)
			}
			f.bodies[r.Method+" "+path] = append(f.bodies[r.Method+" "+path], body)
		}
	}

	write := func(s string) { _, _ = io.WriteString(w, s) }
	notFound := func() {
		w.WriteHeader(http.StatusNotFound)
		write(`{"message": "NotFound"}`)
	}
	switch {
	case path == "/system/status":
		write(`{"version": "4.0.20"}`)
	case path == "/health":
		write(`[]`)
	case path == "/series/lookup":
		if r.URL.Query().Get("term") == "tvdb:999" {
			write(`[]`)
			return
		}
		write(`[{"title": "Sample Series", "year": 1990, "tvdbId": 100, "id": 1, "status": "ended", "network": "Example TV",
		        "seasons": [{"seasonNumber": 0}, {"seasonNumber": 1}, {"seasonNumber": 2}], "genres": ["a","b","c","d"]},
		       {"title": "Old Western", "year": 1949, "tvdbId": 200, "status": "ended", "overview": "` + strings.Repeat("x", 300) + `"}]`)
	case path == "/series" && r.Method == http.MethodGet:
		switch r.URL.Query().Get("tvdbId") {
		case "":
			write(seriesJSON)
		case "100":
			write(`[{"id": 1, "title": "Sample Series", "year": 1990, "tvdbId": 100}]`)
		default:
			write(`[]`)
		}
	case path == "/series" && r.Method == http.MethodPost:
		write(`{"id": 10, "title": "Old Western", "year": 1949, "tvdbId": 200, "monitored": true, "path": "/tv/Old Western"}`)
	case path == "/series/1" && r.Method == http.MethodGet:
		var series []map[string]any
		_ = json.Unmarshal([]byte(seriesJSON), &series)
		b, _ := json.Marshal(series[0])
		_, _ = w.Write(b)
	case path == "/series/1" && r.Method == http.MethodPut:
		write(`{"id": 1, "title": "Sample Series", "year": 1990, "tvdbId": 100, "monitored": false}`)
	case path == "/series/1" && r.Method == http.MethodDelete:
	case strings.HasPrefix(path, "/series/"):
		notFound()
	case path == "/episode":
		if r.URL.Query().Get("seriesId") != "1" {
			write(`[]`)
			return
		}
		write(episodesJSON)
	case path == "/episode/monitor":
		write(`[]`)
	case path == "/wanted/missing":
		write(`{"page": 1, "pageSize": 2, "totalRecords": 5, "records": [
		  {"id": 12, "seriesId": 1, "seasonNumber": 2, "episodeNumber": 1, "title": "Second Episode", "airDateUtc": "1990-09-30T00:00:00Z", "monitored": true,
		   "series": {"title": "Sample Series", "year": 1990}},
		  {"id": 15, "seriesId": 1, "seasonNumber": 2, "episodeNumber": 3, "airDateUtc": "1990-10-13T00:00:00Z", "monitored": true}]}`)
	case path == "/qualityprofile":
		write(`[{"id": 1, "name": "Any"}, {"id": 4, "name": "HD-1080p"}]`)
	case path == "/languageprofile":
		write(`[{"id": 1, "name": "Deprecated"}]`)
	case path == "/rootfolder":
		write(`[{"path": "/tv/", "freeSpace": 107374182400}]`)
	case path == "/tag":
		write(`[{"id": 2, "label": "classics"}]`)
	case path == "/queue":
		write(`{"totalRecords": 1, "records": [{"seriesId": 1, "episodeId": 12, "series": {"title": "Sample Series", "year": 1990},
		  "episode": {"seasonNumber": 2, "episodeNumber": 1, "title": "Second Episode"}, "title": "Sample.Series.S02E01",
		  "status": "downloading", "trackedDownloadState": "downloading", "size": 1000, "sizeleft": 500}]}`)
	case path == "/calendar":
		write(`[{"id": 21, "seriesId": 3, "seasonNumber": 1, "episodeNumber": 2, "airDateUtc": "2026-12-09T20:00:00Z", "monitored": true, "series": {"title": "Future Show", "year": 2027}},
		        {"id": 20, "seriesId": 3, "seasonNumber": 1, "episodeNumber": 1, "title": "Pilot", "airDateUtc": "2026-12-08T20:00:00Z", "monitored": true, "series": {"title": "Future Show", "year": 2027}}]`)
	case path == "/command":
		write(`{"id": 55, "status": "queued"}`)
	default:
		f.t.Errorf("unexpected request %s %s", r.Method, r.URL)
		w.WriteHeader(http.StatusNotFound)
	}
}

func setup(t *testing.T) (*registry.Registry, *fakeSonarr) {
	t.Helper()
	now = func() time.Time { return time.Date(2026, 12, 7, 15, 0, 0, 0, time.UTC) }
	t.Cleanup(func() { now = time.Now })
	fake := &fakeSonarr{t: t, bodies: map[string][]any{}}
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

func TestLookup(t *testing.T) {
	reg, _ := setup(t)
	res := call(t, reg, registry.Read, "lookup", `{"term": "sample series"}`)
	first, second := res["items"].([]any)[0].(map[string]any), res["items"].([]any)[1].(map[string]any)
	if first["in_library"] != true || first["seasons"] != float64(2) || len(first["genres"].([]any)) != 3 {
		t.Errorf("first = %v", first)
	}
	if second["in_library"] != false || len([]rune(second["overview"].(string))) != 161 {
		t.Errorf("second = %v", second)
	}
}

func TestLibrary(t *testing.T) {
	reg, _ := setup(t)
	tests := []struct{ args, want string }{
		{`{}`, `"Future Show","Old Western","Sample Series"`},
		{`{"filter": "SAMPLE"}`, `"Sample Series"`},
		{`{"status": "missing"}`, `"Sample Series"`},
		{`{"status": "continuing"}`, `"Future Show"`},
		{`{"status": "unmonitored"}`, `"Old Western"`},
		{`{"sort": "year", "limit": 2}`, `"Future Show","Sample Series"`},
		{`{"sort": "size", "limit": 1}`, `"Sample Series"`},
	}
	for _, tt := range tests {
		if got := field(call(t, reg, registry.Read, "library", tt.args), "title"); got != tt.want {
			t.Errorf("library %s = %s, want %s", tt.args, got, tt.want)
		}
	}
	sample := call(t, reg, registry.Read, "library", `{"filter": "sample"}`)["items"].([]any)[0].(map[string]any)
	if sample["episodes"] != "10/30" || sample["total_episodes"] != float64(33) || sample["size_gb"] != float64(3) {
		t.Errorf("sample = %v", sample)
	}
}

func TestSeries(t *testing.T) {
	reg, _ := setup(t)
	d := call(t, reg, registry.Read, "series", `{"id": 1}`)
	if d["quality_profile"] != "HD-1080p" || asJSON(d["tags"]) != `["classics"]` || d["episodes"] != "10/30" {
		t.Errorf("detail = %v", d)
	}
	want := `[{"episodes":"0/0","monitored":false,"season":0,"total_episodes":0},{"episodes":"8/8","monitored":true,"season":1,"size_gb":2,"total_episodes":8},{"episodes":"2/22","monitored":true,"season":2,"total_episodes":22}]`
	if got := asJSON(d["seasons"]); got != want {
		t.Errorf("seasons = %s", got)
	}
	if q := d["queue"].([]any); len(q) != 1 || q[0].(map[string]any)["episode"] != "S02E01 Second Episode" {
		t.Errorf("queue = %v", q)
	}

	if err := callErr(t, reg, registry.Read, "series", `{}`); !strings.Contains(err, `pass either "id" or "tvdb_id"`) {
		t.Errorf("err = %s", err)
	}
	if err := callErr(t, reg, registry.Read, "series", `{"id": 99}`); !strings.Contains(err, "no series with id 99") {
		t.Errorf("err = %s", err)
	}
	if err := callErr(t, reg, registry.Read, "series", `{"tvdb_id": 5}`); !strings.Contains(err, "not in the library") {
		t.Errorf("err = %s", err)
	}
}

func TestEpisodes(t *testing.T) {
	reg, _ := setup(t)
	tests := []struct{ args, want string }{
		{`{"id": 1}`, `"S01E01","S02E01","S02E02","S03E01"`},
		{`{"id": 1, "seasons": [2]}`, `"S02E01","S02E02"`},
		{`{"id": 1, "status": "missing"}`, `"S02E01"`},
		{`{"id": 1, "status": "downloaded"}`, `"S01E01"`},
		{`{"id": 1, "status": "unmonitored"}`, `"S02E02"`},
	}
	for _, tt := range tests {
		if got := field(call(t, reg, registry.Read, "episodes", tt.args), "episode"); got != tt.want {
			t.Errorf("episodes %s = %s, want %s", tt.args, got, tt.want)
		}
	}
	first := call(t, reg, registry.Read, "episodes", `{"id": 1, "limit": 1}`)["items"].([]any)[0].(map[string]any)
	if first["quality"] != "DVD" || first["size_gb"] != 0.25 || first["air_date"] != "1990-04-09" {
		t.Errorf("first = %v", first)
	}
	if err := callErr(t, reg, registry.Read, "episodes", `{"id": 99}`); !strings.Contains(err, "no series with id 99") {
		t.Errorf("err = %s", err)
	}
}

func TestWanted(t *testing.T) {
	reg, fake := setup(t)
	res := call(t, reg, registry.Read, "wanted", `{"limit": 1, "offset": 1}`)
	if res["total"] != float64(5) || res["next_offset"] != float64(2) || field(res, "id") != "15" {
		t.Errorf("wanted = %v", res)
	}
	if req := fake.requests[0]; !strings.Contains(req, "pageSize=2") || !strings.Contains(req, "monitored=true") {
		t.Errorf("request = %s", req)
	}
	first := call(t, reg, registry.Read, "wanted", `{}`)["items"].([]any)[0].(map[string]any)
	if first["series"] != "Sample Series (1990)" || first["episode"] != "S02E01" {
		t.Errorf("first = %v", first)
	}
}

func TestQueueAndCalendar(t *testing.T) {
	reg, _ := setup(t)
	row := call(t, reg, registry.Read, "queue", `{}`)["items"].([]any)[0].(map[string]any)
	if row["series"] != "Sample Series (1990)" || row["progress_pct"] != float64(50) || row["episode_id"] != float64(12) {
		t.Errorf("row = %v", row)
	}

	res := call(t, reg, registry.Read, "calendar", `{}`)
	if res["start"] != "2026-12-07" || res["end"] != "2026-12-14" || field(res, "episode") != `"S01E01","S01E02"` {
		t.Errorf("calendar = %v", res)
	}
}

func TestOptions(t *testing.T) {
	reg, _ := setup(t)
	got := asJSON(call(t, reg, registry.Read, "options", ``))
	for _, want := range []string{`"quality_profiles":["Any","HD-1080p"]`, `"root_folders":[{"free_gb":100,"path":"/tv/"}]`, `"series_types":["standard","daily","anime"]`, `"monitor":["all",`} {
		if !strings.Contains(got, want) {
			t.Errorf("options = %s, missing %s", got, want)
		}
	}
}

func TestAdd(t *testing.T) {
	reg, fake := setup(t)
	res := call(t, reg, registry.Write, "add", `{"tvdb_id": 200, "quality_profile": "hd-1080p", "tags": ["Classics"], "monitor": "firstSeason", "search": false}`)
	if res["quality_profile"] != "HD-1080p" || res["searching"] != false || res["path"] != "/tv/Old Western" {
		t.Errorf("result = %v", res)
	}
	body := fake.bodies["POST /series"][0].(map[string]any)
	if body["qualityProfileId"] != float64(4) || body["rootFolderPath"] != "/tv/" || body["title"] != "Old Western" ||
		body["languageProfileId"] != float64(1) || body["seriesType"] != "standard" || body["monitored"] != true || asJSON(body["tags"]) != "[2]" ||
		asJSON(body["addOptions"]) != `{"monitor":"firstSeason","searchForCutoffUnmetEpisodes":false,"searchForMissingEpisodes":false}` {
		t.Errorf("body = %v", body)
	}
	if _, ok := body["id"]; ok {
		t.Errorf("body has an id: %v", body)
	}
}

func TestAddErrors(t *testing.T) {
	reg, _ := setup(t)
	tests := []struct{ args, want string }{
		{`{"tvdb_id": 100}`, "Sample Series (1990) is already in the library with id 1"},
		{`{"tvdb_id": 999}`, "no series found with tvdb_id 999"},
		{`{"tvdb_id": 200, "quality_profile": "4K"}`, `unknown quality_profile "4K". Available: Any, HD-1080p`},
		{`{"tvdb_id": 200, "root_folder": "/shows"}`, `unknown root_folder "/shows". Available: /tv/`},
		{`{"tvdb_id": 200, "tags": ["new"]}`, `unknown tag "new". Available: classics`},
		{`{"tvdb_id": 200, "monitor": "everything"}`, `arg "monitor" must be one of`},
	}
	for _, tt := range tests {
		if err := callErr(t, reg, registry.Write, "add", tt.args); !strings.Contains(err, tt.want) {
			t.Errorf("add %s: err = %s, want %q", tt.args, err, tt.want)
		}
	}
}

func TestRemove(t *testing.T) {
	reg, fake := setup(t)
	res := call(t, reg, registry.Write, "remove", `{"id": 1, "delete_files": true, "exclude": true}`)
	if res["files_deleted"] != true || res["removed"].(map[string]any)["title"] != "Sample Series" {
		t.Errorf("result = %v", res)
	}
	if last := fake.requests[len(fake.requests)-1]; last != "DELETE /series/1?addImportListExclusion=true&deleteFiles=true" {
		t.Errorf("request = %s", last)
	}
}

func TestSearch(t *testing.T) {
	reg, fake := setup(t)
	call(t, reg, registry.Write, "search", `{"id": 1}`)
	call(t, reg, registry.Write, "search", `{"id": 1, "seasons": [1, 2]}`)
	res := call(t, reg, registry.Write, "search", `{"episode_ids": [12, 13]}`)
	if asJSON(res["command_ids"]) != "[55]" {
		t.Errorf("search = %v", res)
	}
	want := `[{"name":"SeriesSearch","seriesId":1},{"name":"SeasonSearch","seasonNumber":1,"seriesId":1},{"name":"SeasonSearch","seasonNumber":2,"seriesId":1},{"episodeIds":[12,13],"name":"EpisodeSearch"}]`
	if got := asJSON(fake.bodies["POST /command"]); got != want {
		t.Errorf("commands = %s", got)
	}
	for _, args := range []string{`{}`, `{"id": 1, "episode_ids": [12]}`} {
		if err := callErr(t, reg, registry.Write, "search", args); !strings.Contains(err, `pass either "id"`) {
			t.Errorf("search %s: err = %s", args, err)
		}
	}
	if err := callErr(t, reg, registry.Write, "search", `{"id": 99}`); !strings.Contains(err, "no series with id 99") {
		t.Errorf("err = %s", err)
	}
}

func TestMonitor(t *testing.T) {
	reg, fake := setup(t)
	res := call(t, reg, registry.Write, "monitor", `{"id": 1, "monitored": false}`)
	if res["series"].(map[string]any)["monitored"] != false {
		t.Errorf("monitor = %v", res)
	}
	body := fake.bodies["PUT /series/1"][0].(map[string]any)
	if body["monitored"] != false || body["title"] != "Sample Series" || body["qualityProfileId"] != float64(4) {
		t.Errorf("put body = %v", body)
	}

	call(t, reg, registry.Write, "monitor", `{"id": 1, "seasons": [2], "monitored": false}`)
	body = fake.bodies["PUT /series/1"][1].(map[string]any)
	if body["monitored"] != true || asJSON(body["seasons"].([]any)[2].(map[string]any)["monitored"]) != "false" {
		t.Errorf("season put body = %v", body)
	}
	if err := callErr(t, reg, registry.Write, "monitor", `{"id": 1, "seasons": [9], "monitored": true}`); !strings.Contains(err, "has no season 9") {
		t.Errorf("err = %s", err)
	}

	call(t, reg, registry.Write, "monitor", `{"episode_ids": [12], "monitored": true}`)
	if got := asJSON(fake.bodies["PUT /episode/monitor"]); got != `[{"episodeIds":[12],"monitored":true}]` {
		t.Errorf("episode monitor = %s", got)
	}
}

func TestReadOnly(t *testing.T) {
	svc := NewService(&config.Service{URL: "http://sonarr", APIKey: "key", ReadOnly: true, Timeout: time.Second}, "test")
	_, err := registry.New(svc).Dispatch(context.Background(), registry.Write, Name, "add", json.RawMessage(`{"tvdb_id": 1}`))
	if err == nil || !strings.Contains(err.Error(), "read-only") {
		t.Errorf("err = %v", err)
	}
}
