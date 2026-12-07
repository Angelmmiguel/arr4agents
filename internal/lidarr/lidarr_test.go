package lidarr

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

// fakeLidarr serves canned responses and records write requests.
type fakeLidarr struct {
	t        *testing.T
	requests []string // "METHOD path?query"
	bodies   map[string][]any
}

const (
	joplinMBID    = "aec8a328-d2e8-4780-b2ea-318c7f8d6f75"
	mozartMBID    = "b972f589-fb0e-474e-b64a-803b0364fa75"
	beethovenMBID = "1f9df192-a621-4f54-8850-2c5373b7eac9"
)

const artistsJSON = `[
  {"id": 1, "artistName": "Scott Joplin", "sortName": "joplin, scott", "foreignArtistId": "` + joplinMBID + `", "status": "ended", "artistType": "Person",
   "monitored": true, "qualityProfileId": 2, "metadataProfileId": 1, "tags": [3], "added": "2024-01-01T00:00:00Z",
   "statistics": {"albumCount": 3, "trackFileCount": 10, "trackCount": 20, "totalTrackCount": 50, "sizeOnDisk": 1073741824}},
  {"id": 2, "artistName": "Wolfgang Amadeus Mozart", "sortName": "mozart, wolfgang amadeus", "foreignArtistId": "` + mozartMBID + `", "monitored": false, "added": "2024-02-01T00:00:00Z",
   "statistics": {"albumCount": 9, "trackFileCount": 0, "trackCount": 0, "totalTrackCount": 300}}
]`

const albumsJSON = `[
  {"id": 11, "title": "Maple Leaf Rag", "artistId": 1, "albumType": "Single", "releaseDate": "1916-04-01T00:00:00Z", "monitored": true,
   "statistics": {"trackFileCount": 2, "trackCount": 2, "totalTrackCount": 2, "sizeOnDisk": 104857600}},
  {"id": 12, "title": "The Entertainer", "artistId": 1, "albumType": "Single", "releaseDate": "1917-01-01T00:00:00Z", "monitored": true,
   "statistics": {"trackFileCount": 0, "trackCount": 4, "totalTrackCount": 4}},
  {"id": 13, "title": "Treemonisha", "artistId": 1, "albumType": "Album", "releaseDate": "1915-01-01T00:00:00Z", "monitored": false,
   "statistics": {"trackFileCount": 0, "trackCount": 0, "totalTrackCount": 20}},
  {"id": 14, "title": "Future Rags", "artistId": 1, "albumType": "Album", "releaseDate": "2030-01-01T00:00:00Z", "monitored": true,
   "statistics": {"trackFileCount": 0, "trackCount": 10, "totalTrackCount": 10}}
]`

func (f *fakeLidarr) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Api-Key") != "key" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/api/v1")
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
	switch {
	case path == "/system/status":
		write(`{"version": "3.1.6"}`)
	case path == "/health":
		write(`[{"type": "error", "message": "No indexers available"}]`)
	case path == "/artist/lookup":
		switch r.URL.Query().Get("term") {
		case "lidarr:" + beethovenMBID:
			write(`[{"artistName": "Ludwig van Beethoven", "foreignArtistId": "` + beethovenMBID + `", "images": []},
			        {"artistName": "Other", "foreignArtistId": "x"}]`)
		case "joplin":
			write(`[{"id": 1, "artistName": "Scott Joplin", "foreignArtistId": "` + joplinMBID + `", "disambiguation": "composer and pianist", "genres": ["a","b","c","d"]},
			        {"artistName": "Joplin Tribute", "foreignArtistId": "y", "overview": "` + strings.Repeat("x", 300) + `"}]`)
		default:
			write(`[]`)
		}
	case path == "/album/lookup":
		write(`[{"title": "Maple Leaf Rag", "foreignAlbumId": "m1", "albumType": "Single", "releaseDate": "1916-04-01T00:00:00Z",
		        "artist": {"artistName": "Scott Joplin", "foreignArtistId": "` + joplinMBID + `"}}]`)
	case path == "/artist" && r.Method == http.MethodGet:
		switch r.URL.Query().Get("mbId") {
		case "":
			write(artistsJSON)
		case joplinMBID:
			write(`[{"id": 1, "artistName": "Scott Joplin", "foreignArtistId": "` + joplinMBID + `"}]`)
		default:
			write(`[]`)
		}
	case path == "/artist" && r.Method == http.MethodPost:
		write(`{"id": 10, "artistName": "Ludwig van Beethoven", "foreignArtistId": "` + beethovenMBID + `", "monitored": true, "path": "/music/Ludwig van Beethoven"}`)
	case path == "/artist/1" && r.Method == http.MethodGet:
		var artists []map[string]any
		_ = json.Unmarshal([]byte(artistsJSON), &artists)
		b, _ := json.Marshal(artists[0])
		_, _ = w.Write(b)
	case path == "/artist/1" && r.Method == http.MethodPut:
		write(`{"id": 1, "artistName": "Scott Joplin", "foreignArtistId": "` + joplinMBID + `", "monitored": false}`)
	case path == "/artist/1" && r.Method == http.MethodDelete:
	case strings.HasPrefix(path, "/artist/"):
		w.WriteHeader(http.StatusNotFound)
		write(`{"message": "NotFound"}`)
	case path == "/album":
		write(albumsJSON)
	case path == "/album/monitor":
		write(`[]`)
	case path == "/wanted/missing":
		write(`{"page": 1, "totalRecords": 3, "records": [
		  {"id": 12, "title": "The Entertainer", "artistId": 1, "releaseDate": "1917-01-01T00:00:00Z", "monitored": true, "artist": {"artistName": "Scott Joplin"}},
		  {"id": 15, "title": "Elite Syncopations", "artistId": 1, "monitored": true}]}`)
	case path == "/qualityprofile":
		write(`[{"id": 1, "name": "Any"}, {"id": 2, "name": "Lossless"}]`)
	case path == "/metadataprofile":
		write(`[{"id": 1, "name": "Standard"}, {"id": 2, "name": "None"}]`)
	case path == "/rootfolder":
		write(`[{"path": "/music/", "freeSpace": 107374182400, "defaultQualityProfileId": 2, "defaultMetadataProfileId": 1}]`)
	case path == "/tag":
		write(`[{"id": 3, "label": "classical"}]`)
	case path == "/queue":
		write(`{"totalRecords": 1, "records": [{"artistId": 1, "albumId": 12, "artist": {"artistName": "Scott Joplin"}, "album": {"title": "The Entertainer"},
		  "title": "Scott Joplin - The Entertainer", "status": "downloading", "size": 400, "sizeleft": 100}]}`)
	case path == "/calendar":
		write(`[{"id": 14, "title": "Future Rags", "artistId": 1, "releaseDate": "2026-12-20T00:00:00Z", "monitored": true, "artist": {"artistName": "Scott Joplin"}}]`)
	case path == "/command":
		write(`{"id": 55, "status": "queued"}`)
	default:
		f.t.Errorf("unexpected request %s %s", r.Method, r.URL)
		w.WriteHeader(http.StatusNotFound)
	}
}

func setup(t *testing.T) (*registry.Registry, *fakeLidarr) {
	t.Helper()
	now = func() time.Time { return time.Date(2026, 12, 7, 15, 0, 0, 0, time.UTC) }
	t.Cleanup(func() { now = time.Now })
	fake := &fakeLidarr{t: t, bodies: map[string][]any{}}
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

func TestStatus(t *testing.T) {
	reg, _ := setup(t)
	if got := asJSON(call(t, reg, registry.Read, "status", ``)); got != `{"health":["error: No indexers available"],"version":"3.1.6"}` {
		t.Errorf("status = %s", got)
	}
}

func TestLookup(t *testing.T) {
	reg, _ := setup(t)
	res := call(t, reg, registry.Read, "lookup", `{"term": "joplin"}`)
	first, second := res["items"].([]any)[0].(map[string]any), res["items"].([]any)[1].(map[string]any)
	if first["in_library"] != true || first["mbid"] != joplinMBID || len(first["genres"].([]any)) != 3 {
		t.Errorf("first = %v", first)
	}
	if second["in_library"] != false || len([]rune(second["overview"].(string))) != 161 {
		t.Errorf("second = %v", second)
	}

	album := call(t, reg, registry.Read, "lookup", `{"term": "maple leaf rag", "type": "album"}`)["items"].([]any)[0].(map[string]any)
	if album["artist_mbid"] != joplinMBID || album["release_date"] != "1916-04-01" || album["artist"] != "Scott Joplin" {
		t.Errorf("album = %v", album)
	}
}

func TestLibrary(t *testing.T) {
	reg, _ := setup(t)
	tests := []struct{ args, want string }{
		{`{}`, `"Scott Joplin","Wolfgang Amadeus Mozart"`},
		{`{"filter": "MOZART"}`, `"Wolfgang Amadeus Mozart"`},
		{`{"status": "missing"}`, `"Scott Joplin"`},
		{`{"status": "unmonitored"}`, `"Wolfgang Amadeus Mozart"`},
		{`{"sort": "added", "limit": 1}`, `"Wolfgang Amadeus Mozart"`},
	}
	for _, tt := range tests {
		if got := field(call(t, reg, registry.Read, "library", tt.args), "name"); got != tt.want {
			t.Errorf("library %s = %s, want %s", tt.args, got, tt.want)
		}
	}
	joplin := call(t, reg, registry.Read, "library", `{"limit": 1}`)["items"].([]any)[0].(map[string]any)
	if joplin["tracks"] != "10/20" || joplin["total_tracks"] != float64(50) || joplin["albums"] != float64(3) || joplin["size_gb"] != float64(1) {
		t.Errorf("joplin = %v", joplin)
	}
}

func TestArtist(t *testing.T) {
	reg, _ := setup(t)
	for _, args := range []string{`{"id": 1}`, `{"mbid": "` + joplinMBID + `"}`} {
		d := call(t, reg, registry.Read, "artist", args)
		if d["name"] != "Scott Joplin" {
			t.Errorf("artist %s = %v", args, d)
		}
	}
	d := call(t, reg, registry.Read, "artist", `{"id": 1}`)
	if d["quality_profile"] != "Lossless" || d["metadata_profile"] != "Standard" || asJSON(d["tags"]) != `["classical"]` {
		t.Errorf("detail = %v", d)
	}
	if q := d["queue"].([]any); len(q) != 1 || q[0].(map[string]any)["album"] != "The Entertainer" || q[0].(map[string]any)["progress_pct"] != float64(75) {
		t.Errorf("queue = %v", q)
	}

	if err := callErr(t, reg, registry.Read, "artist", `{}`); !strings.Contains(err, `pass either "id" or "mbid"`) {
		t.Errorf("err = %s", err)
	}
	if err := callErr(t, reg, registry.Read, "artist", `{"id": 99}`); !strings.Contains(err, "no artist with id 99") {
		t.Errorf("err = %s", err)
	}
	if err := callErr(t, reg, registry.Read, "artist", `{"mbid": "nope"}`); !strings.Contains(err, "not in the library") {
		t.Errorf("err = %s", err)
	}
}

func TestAlbums(t *testing.T) {
	reg, _ := setup(t)
	tests := []struct{ args, want string }{
		{`{"id": 1}`, `"Future Rags","The Entertainer","Maple Leaf Rag","Treemonisha"`},
		{`{"id": 1, "status": "missing"}`, `"The Entertainer"`},
		{`{"id": 1, "status": "downloaded"}`, `"Maple Leaf Rag"`},
		{`{"id": 1, "status": "unmonitored"}`, `"Treemonisha"`},
	}
	for _, tt := range tests {
		if got := field(call(t, reg, registry.Read, "albums", tt.args), "title"); got != tt.want {
			t.Errorf("albums %s = %s, want %s", tt.args, got, tt.want)
		}
	}
	rag := call(t, reg, registry.Read, "albums", `{"id": 1, "status": "downloaded"}`)["items"].([]any)[0].(map[string]any)
	if rag["tracks"] != "2/2" || rag["artist"] != "Scott Joplin" || rag["release_date"] != "1916-04-01" {
		t.Errorf("rag = %v", rag)
	}
	if err := callErr(t, reg, registry.Read, "albums", `{"id": 99}`); !strings.Contains(err, "no artist with id 99") {
		t.Errorf("err = %s", err)
	}
}

func TestWantedQueueCalendar(t *testing.T) {
	reg, fake := setup(t)
	res := call(t, reg, registry.Read, "wanted", `{"limit": 1, "offset": 1}`)
	if res["total"] != float64(3) || res["next_offset"] != float64(2) || field(res, "id") != "15" {
		t.Errorf("wanted = %v", res)
	}
	if req := fake.requests[0]; !strings.Contains(req, "pageSize=2") || !strings.Contains(req, "includeArtist=true") {
		t.Errorf("request = %s", req)
	}

	row := call(t, reg, registry.Read, "queue", `{}`)["items"].([]any)[0].(map[string]any)
	if row["artist"] != "Scott Joplin" || row["album_id"] != float64(12) {
		t.Errorf("row = %v", row)
	}

	cal := call(t, reg, registry.Read, "calendar", `{}`)
	if cal["start"] != "2026-12-07" || cal["end"] != "2027-01-06" || field(cal, "release_date") != `"2026-12-20"` {
		t.Errorf("calendar = %v", cal)
	}
}

func TestOptions(t *testing.T) {
	reg, _ := setup(t)
	got := asJSON(call(t, reg, registry.Read, "options", ``))
	for _, want := range []string{`"quality_profiles":["Any","Lossless"]`, `"metadata_profiles":["Standard","None"]`, `"monitor":["all",`, `"tags":["classical"]`} {
		if !strings.Contains(got, want) {
			t.Errorf("options = %s, missing %s", got, want)
		}
	}
}

func TestAdd(t *testing.T) {
	reg, fake := setup(t)
	res := call(t, reg, registry.Write, "add", `{"mbid": "`+beethovenMBID+`", "tags": ["Classical"], "monitor": "latest"}`)
	if res["quality_profile"] != "Lossless" || res["metadata_profile"] != "Standard" || res["searching"] != true || res["path"] != "/music/Ludwig van Beethoven" {
		t.Errorf("result = %v", res)
	}
	body := fake.bodies["POST /artist"][0].(map[string]any)
	if body["qualityProfileId"] != float64(2) || body["metadataProfileId"] != float64(1) || body["rootFolderPath"] != "/music/" ||
		body["artistName"] != "Ludwig van Beethoven" || body["monitored"] != true || asJSON(body["tags"]) != "[3]" ||
		asJSON(body["addOptions"]) != `{"monitor":"latest","monitored":true,"searchForMissingAlbums":true}` {
		t.Errorf("body = %v", body)
	}

	call(t, reg, registry.Write, "add", `{"mbid": "`+beethovenMBID+`", "monitor": "none", "quality_profile": "any"}`)
	body = fake.bodies["POST /artist"][1].(map[string]any)
	if body["qualityProfileId"] != float64(1) || body["monitored"] != false || asJSON(body["addOptions"]) != `{"monitor":"none","monitored":false,"searchForMissingAlbums":false}` {
		t.Errorf("body without monitoring = %v", body)
	}
}

func TestAddErrors(t *testing.T) {
	reg, _ := setup(t)
	tests := []struct{ args, want string }{
		{`{"mbid": "` + joplinMBID + `"}`, "Scott Joplin is already in the library with id 1"},
		{`{"mbid": "nope"}`, `no artist found with mbid "nope"`},
		{`{"mbid": "` + beethovenMBID + `", "quality_profile": "MP3"}`, `unknown quality_profile "MP3". Available: Any, Lossless`},
		{`{"mbid": "` + beethovenMBID + `", "metadata_profile": "All"}`, `unknown metadata_profile "All". Available: Standard, None`},
		{`{"mbid": "` + beethovenMBID + `", "root_folder": "/audio"}`, `unknown root_folder "/audio". Available: /music/`},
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
	if res["files_deleted"] != true || res["removed"].(map[string]any)["name"] != "Scott Joplin" {
		t.Errorf("result = %v", res)
	}
	if last := fake.requests[len(fake.requests)-1]; last != "DELETE /artist/1?addImportListExclusion=false&deleteFiles=true" {
		t.Errorf("request = %s", last)
	}
}

func TestSearchAndMonitor(t *testing.T) {
	reg, fake := setup(t)
	call(t, reg, registry.Write, "search", `{"id": 1}`)
	call(t, reg, registry.Write, "search", `{"album_ids": [11, 12]}`)
	if got := asJSON(fake.bodies["POST /command"]); got != `[{"artistId":1,"name":"ArtistSearch"},{"albumIds":[11,12],"name":"AlbumSearch"}]` {
		t.Errorf("commands = %s", got)
	}
	if err := callErr(t, reg, registry.Write, "search", `{"id": 1, "album_ids": [11]}`); !strings.Contains(err, `pass either "id" or "album_ids"`) {
		t.Errorf("err = %s", err)
	}

	res := call(t, reg, registry.Write, "monitor", `{"id": 1, "monitored": false}`)
	if res["monitored"] != false {
		t.Errorf("monitor = %v", res)
	}
	body := fake.bodies["PUT /artist/1"][0].(map[string]any)
	if body["monitored"] != false || body["artistName"] != "Scott Joplin" || body["qualityProfileId"] != float64(2) {
		t.Errorf("put body = %v", body)
	}
	call(t, reg, registry.Write, "monitor", `{"album_ids": [12], "monitored": true}`)
	if got := asJSON(fake.bodies["PUT /album/monitor"]); got != `[{"albumIds":[12],"monitored":true}]` {
		t.Errorf("album monitor = %s", got)
	}
	if err := callErr(t, reg, registry.Write, "monitor", `{"id": 99, "monitored": true}`); !strings.Contains(err, "no artist with id 99") {
		t.Errorf("err = %s", err)
	}
}

func TestReadOnly(t *testing.T) {
	svc := NewService(&config.Service{URL: "http://lidarr", APIKey: "key", ReadOnly: true, Timeout: time.Second}, "test")
	_, err := registry.New(svc).Dispatch(context.Background(), registry.Write, Name, "add", json.RawMessage(`{"mbid": "x"}`))
	if err == nil || !strings.Contains(err.Error(), "read-only") {
		t.Errorf("err = %v", err)
	}
}
