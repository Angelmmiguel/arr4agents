package qbittorrent

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Angelmmiguel/arr4agents/internal/config"
	"github.com/Angelmmiguel/arr4agents/internal/registry"
)

const (
	hashNosferatu = "1111111111111111111111111111111111111111"
	hashMoon      = "2222222222222222222222222222222222222222"
	hashTrain     = "3333333333333333333333333333333333333333"
	hashShow      = "4444444444444444444444444444444444444444"
	hashRag       = "5555555555555555555555555555555555555555"
)

// Added on 2026-12-01 to 2026-12-05, one per day.
const torrentsJSON = `[
  {"hash": "1111111111111111111111111111111111111111", "name": "Nosferatu (1922)", "state": "downloading", "progress": 0.4567, "size": 2147483648, "total_size": 2147483648,
   "dlspeed": 2097152, "upspeed": 1024, "eta": 3700, "ratio": 0.0123, "category": "radarr", "tags": "", "added_on": 1796342400, "num_seeds": 5, "num_leechs": 2},
  {"hash": "2222222222222222222222222222222222222222", "name": "A Trip to the Moon (1902)", "state": "stalledUP", "progress": 1, "size": 524288000, "total_size": 524288000,
   "eta": 8640000, "ratio": 2.5, "category": "radarr", "tags": "keep, public-domain", "added_on": 1796169600, "completion_on": 1796176000, "num_seeds": 0, "num_leechs": 0},
  {"hash": "3333333333333333333333333333333333333333", "name": "The Great Train Robbery (1903)", "state": "pausedDL", "progress": 0.1, "size": 1073741824,
   "eta": 8640000, "ratio": 0, "category": "", "tags": "", "added_on": 1796256000},
  {"hash": "4444444444444444444444444444444444444444", "name": "Example Show S01", "state": "error", "progress": 0.5, "size": 4294967296,
   "eta": 8640000, "ratio": 0, "category": "sonarr", "tags": "", "added_on": 1796428800},
  {"hash": "5555555555555555555555555555555555555555", "name": "Maple Leaf Rag", "state": "stalledDL", "progress": 0, "size": 0, "total_size": -1,
   "eta": 8640000, "ratio": 0, "category": "lidarr", "tags": "", "added_on": 1796515200, "last_activity": 1796515200}
]`

// fakeQbit serves canned responses and records write requests.
type fakeQbit struct {
	t        *testing.T
	v4       bool // answer 404 to the 5.0 endpoint names, and "Ok." to add
	session  string
	logins   int
	requests []string // "path form"
	altMode  bool
}

func (f *fakeQbit) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/v2")
	write := func(s string) { _, _ = io.WriteString(w, s) }

	if path == "/auth/login" {
		_ = r.ParseForm()
		if r.Form.Get("username") != "admin" || r.Form.Get("password") != "secret-pass" {
			w.WriteHeader(http.StatusUnauthorized)
			write("Unauthorized")
			return
		}
		f.logins++
		f.session = "sid" + string(rune('0'+f.logins))
		http.SetCookie(w, &http.Cookie{Name: "SID", Value: f.session, Path: "/"})
		w.WriteHeader(http.StatusNoContent)
		return
	}
	cookie, _ := r.Cookie("SID")
	authorized := r.Header.Get("Authorization") == "Bearer qbt_key" || (cookie != nil && cookie.Value == f.session && f.session != "")
	if !authorized {
		w.WriteHeader(http.StatusForbidden)
		write("Forbidden")
		return
	}

	if r.Method == http.MethodPost {
		_ = r.ParseForm()
		f.requests = append(f.requests, path+" "+r.PostForm.Encode())
	}
	q := r.URL.Query()
	switch {
	case path == "/app/version":
		write("v5.3.1")
	case path == "/app/webapiVersion":
		write("2.16.2")
	case path == "/app/preferences":
		write(`{"save_path": "/downloads", "dl_limit": 0}`)
	case path == "/sync/maindata":
		var list []map[string]any
		_ = json.Unmarshal([]byte(torrentsJSON), &list)
		torrents := map[string]any{}
		for _, t := range list {
			torrents[t["hash"].(string)] = t
		}
		b, _ := json.Marshal(map[string]any{
			"server_state": map[string]any{
				"connection_status": "firewalled", "dht_nodes": 300, "dl_info_speed": 2097152, "up_info_speed": 0,
				"dl_rate_limit": 0, "up_rate_limit": 102400, "free_space_on_disk": 107374182400, "use_alt_speed_limits": false, "global_ratio": "1.25",
			},
			"torrents": torrents,
		})
		_, _ = w.Write(b)
	case path == "/torrents/info":
		var list []map[string]any
		_ = json.Unmarshal([]byte(torrentsJSON), &list)
		out := []map[string]any{}
		for _, t := range list {
			if c := q.Get("category"); c != "" && t["category"] != c {
				continue
			}
			if h := q.Get("hashes"); h != "" && t["hash"] != h {
				continue
			}
			out = append(out, t)
		}
		b, _ := json.Marshal(out)
		_, _ = w.Write(b)
	case path == "/torrents/properties":
		write(`{"comment": "Restored print", "is_private": false, "pieces_num": 100, "pieces_have": 45}`)
	case path == "/torrents/trackers":
		write(`[
		  {"url": "** [DHT] **", "status": 2, "num_seeds": 3},
		  {"url": "udp://tracker.example.org:1337/announce", "status": 2, "msg": "", "num_seeds": 10, "num_peers": 4},
		  {"url": "https://private.example.net/a1b2c3d4e5/announce", "status": 4, "msg": "unregistered torrent", "num_seeds": -1, "num_peers": -1}
		]`)
	case path == "/torrents/files":
		write(`[
		  {"index": 0, "name": "Nosferatu (1922)/Nosferatu.mkv", "size": 2000000000, "progress": 0.5, "priority": 1},
		  {"index": 1, "name": "Nosferatu (1922)/Extras/Interview.mkv", "size": 147483648, "progress": 0, "priority": 0},
		  {"index": 2, "name": "Nosferatu (1922)/poster.jpg", "size": 1000, "progress": 1, "priority": 7}
		]`)
	case path == "/torrents/categories":
		write(`{"radarr": {"name": "radarr", "savePath": "/downloads/movies"}, "sonarr": {"name": "sonarr", "savePath": ""}, "lidarr": {"name": "lidarr", "savePath": ""}}`)
	case path == "/torrents/tags":
		write(`["public-domain", "keep"]`)
	case path == "/log/main":
		if q.Get("warning") != "true" || q.Get("normal") != "false" {
			f.t.Errorf("log query = %s", r.URL.RawQuery)
		}
		write(`[
		  {"id": 1, "message": "File error alert. Torrent: \"Example Show S01\". Reason: Permission denied", "timestamp": 1796428800, "type": 4},
		  {"id": 2, "message": "Disk is full", "timestamp": 1796432400, "type": 8}
		]`)
	case path == "/torrents/add":
		if f.v4 {
			write("Ok.")
			return
		}
		if strings.Contains(r.PostForm.Get("urls"), hashMoon) {
			w.WriteHeader(http.StatusConflict)
			write("Conflict")
			return
		}
		write(`{"added_torrent_ids": ["aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"], "success_count": 1, "failure_count": 0, "pending_count": 0}`)
	case path == "/torrents/stop" || path == "/torrents/start":
		if f.v4 {
			w.WriteHeader(http.StatusNotFound)
			write("Not Found")
		}
	case path == "/torrents/pause" || path == "/torrents/resume":
		if !f.v4 {
			w.WriteHeader(http.StatusNotFound)
			write("Endpoint does not exist")
		}
	case path == "/torrents/filePrio":
		if r.PostForm.Get("hash") == hashRag {
			w.WriteHeader(http.StatusConflict)
			write("Torrent's metadata has not yet downloaded")
		}
	case path == "/transfer/speedLimitsMode":
		if f.altMode {
			write("1")
		} else {
			write("0")
		}
	case path == "/transfer/toggleSpeedLimitsMode":
		f.altMode = !f.altMode
	case path == "/transfer/info":
		write(`{"dl_rate_limit": 512000, "up_rate_limit": 0}`)
	case r.Method == http.MethodPost:
		// Other writes succeed with an empty body.
	default:
		f.t.Errorf("unexpected request %s %s", r.Method, r.URL)
		w.WriteHeader(http.StatusNotFound)
	}
}

func setupWith(t *testing.T, fake *fakeQbit, cfg config.Service) *registry.Registry {
	t.Helper()
	fake.t = t
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	cfg.URL = srv.URL
	cfg.Timeout = 5 * time.Second
	now = func() time.Time { return time.Date(2026, 12, 6, 2, 0, 0, 0, time.UTC) }
	t.Cleanup(func() { now = time.Now })
	return registry.New(NewService(&cfg, "test"))
}

func setup(t *testing.T) (*registry.Registry, *fakeQbit) {
	t.Helper()
	fake := &fakeQbit{}
	return setupWith(t, fake, config.Service{APIKey: "qbt_key"}), fake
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
	res := call(t, reg, registry.Read, "status", ``)
	want := `{"alternative_limits":false,"api_version":"2.16.2","by_state":{"error":1,"seeding":1,"stalled":1,"stopped":1,"downloading":1},` +
		`"connection":"firewalled","dht_nodes":300,"download_limit":"unlimited","download_speed":"2.0 MB/s","free_space":"100.0 GB","global_ratio":"1.25",` +
		`"torrents":5,"upload_limit":"100.0 KB/s","upload_speed":"0 B/s","version":"v5.3.1"}`
	warnings := res["warnings"]
	delete(res, "warnings")
	var wantMap map[string]any
	_ = json.Unmarshal([]byte(want), &wantMap)
	if asJSON(res) != asJSON(wantMap) {
		t.Errorf("status = %s", asJSON(res))
	}
	if w := asJSON(warnings); !strings.Contains(w, "firewalled") || !strings.Contains(w, "1 torrents with errors") {
		t.Errorf("warnings = %s", w)
	}
}

func TestTorrents(t *testing.T) {
	reg, _ := setup(t)
	res := call(t, reg, registry.Read, "torrents", ``)
	if res["total"] != float64(5) || field(res, "name") != `"Maple Leaf Rag","Example Show S01","Nosferatu (1922)","The Great Train Robbery (1903)","A Trip to the Moon (1902)"` {
		t.Errorf("torrents = %v", res)
	}
	items := res["items"].([]any)
	nosferatu := asJSON(items[2])
	if nosferatu != `{"added":"2026-12-04","category":"radarr","down":"2.0 MB/s","eta":"1h 1m","hash":"1111111111111111111111111111111111111111","name":"Nosferatu (1922)","peers":2,"progress":45.6,"ratio":0.01,"seeds":5,"size":"2.0 GB","state":"downloading","up":"1.0 KB/s"}` {
		t.Errorf("nosferatu = %s", nosferatu)
	}
	if moon := items[4].(map[string]any); asJSON(moon["tags"]) != `["keep","public-domain"]` || moon["eta"] != nil || moon["state"] != "seeding" {
		t.Errorf("moon = %v", moon)
	}
	if rag := items[0].(map[string]any); rag["size"] != "unknown" || rag["state"] != "stalled" {
		t.Errorf("rag = %v", rag)
	}

	for args, want := range map[string]string{
		`{"status": "downloading"}`:                  `"Maple Leaf Rag","Nosferatu (1922)"`,
		`{"status": "seeding"}`:                      `"A Trip to the Moon (1902)"`,
		`{"status": "completed"}`:                    `"A Trip to the Moon (1902)"`,
		`{"status": "stopped"}`:                      `"The Great Train Robbery (1903)"`,
		`{"status": "active"}`:                       `"Nosferatu (1922)"`,
		`{"status": "stalled"}`:                      `"Maple Leaf Rag"`,
		`{"status": "errored"}`:                      `"Example Show S01"`,
		`{"category": "radarr", "sort": "name"}`:     `"A Trip to the Moon (1902)","Nosferatu (1922)"`,
		`{"tag": "keep"}`:                            `"A Trip to the Moon (1902)"`,
		`{"filter": "TRAIN"}`:                        `"The Great Train Robbery (1903)"`,
		`{"sort": "size", "limit": 2}`:               `"Example Show S01","Nosferatu (1922)"`,
		`{"sort": "ratio", "limit": 1}`:              `"A Trip to the Moon (1902)"`,
		`{"sort": "progress", "limit": 2}`:           `"A Trip to the Moon (1902)","Example Show S01"`,
		`{"sort": "speed", "limit": 1}`:              `"Nosferatu (1922)"`,
		`{"sort": "added", "limit": 2, "offset": 3}`: `"The Great Train Robbery (1903)","A Trip to the Moon (1902)"`,
	} {
		if got := field(call(t, reg, registry.Read, "torrents", args), "name"); got != want {
			t.Errorf("torrents %s = %s, want %s", args, got, want)
		}
	}
	if got := callErr(t, reg, registry.Read, "torrents", `{"status": "paused"}`); !strings.Contains(got, "must be one of") {
		t.Errorf("bad status error = %s", got)
	}
}

func TestTorrent(t *testing.T) {
	reg, _ := setup(t)
	res := call(t, reg, registry.Read, "torrent", `{"hash": "`+strings.ToUpper(hashNosferatu)+`"}`)
	if res["name"] != "Nosferatu (1922)" || res["files"] != float64(3) || res["comment"] != "Restored print" || res["private"] != false {
		t.Errorf("torrent = %v", res)
	}
	if res["seeds"] != "5 connected, 0 in swarm" || res["eta"] != "1h 1m" || res["hint"] != nil {
		t.Errorf("torrent = %v", res)
	}
	// DHT is hidden, and the passkey in the private tracker URL is dropped.
	if got := asJSON(res["trackers"]); got != `[{"peers":4,"seeds":10,"status":"working","url":"udp://tracker.example.org:1337/announce"},{"message":"unregistered torrent","status":"not working","url":"https://private.example.net/…"}]` {
		t.Errorf("trackers = %s", got)
	}

	if res := call(t, reg, registry.Read, "torrent", `{"hash": "`+hashShow+`"}`); !strings.Contains(asJSON(res["hint"]), "query qbittorrent log") {
		t.Errorf("error torrent hint = %v", res["hint"])
	}
	if res := call(t, reg, registry.Read, "torrent", `{"hash": "`+hashRag+`"}`); res["size"] != "unknown" || res["total_size"] != "unknown" || res["last_activity"] != "2h ago" {
		t.Errorf("rag = %v", res)
	}

	if got := callErr(t, reg, registry.Read, "torrent", `{"hash": "6666666666666666666666666666666666666666"}`); !strings.Contains(got, "no torrent with hash") {
		t.Errorf("missing torrent error = %s", got)
	}
	if got := callErr(t, reg, registry.Read, "torrent", `{"hash": "Nosferatu"}`); !strings.Contains(got, "is not a torrent hash") {
		t.Errorf("bad hash error = %s", got)
	}
}

func TestFiles(t *testing.T) {
	reg, _ := setup(t)
	res := call(t, reg, registry.Read, "files", `{"hash": "`+hashNosferatu+`"}`)
	if got := asJSON(res["items"]); got != `[{"index":0,"name":"Nosferatu (1922)/Nosferatu.mkv","priority":"normal","progress":50,"size":"1.9 GB"},`+
		`{"index":1,"name":"Nosferatu (1922)/Extras/Interview.mkv","priority":"skip","progress":0,"size":"140.7 MB"},`+
		`{"index":2,"name":"Nosferatu (1922)/poster.jpg","priority":"maximum","progress":100,"size":"1000 B"}]` {
		t.Errorf("files = %s", got)
	}
	if got := field(call(t, reg, registry.Read, "files", `{"hash": "`+hashNosferatu+`", "filter": "extras"}`), "index"); got != "1" {
		t.Errorf("filtered files = %s", got)
	}
}

func TestCategoriesAndLog(t *testing.T) {
	reg, _ := setup(t)
	if got := asJSON(call(t, reg, registry.Read, "categories", ``)); got != `{"categories":[{"name":"lidarr"},{"name":"radarr","save_path":"/downloads/movies"},{"name":"sonarr"}],"default_save_path":"/downloads","tags":["keep","public-domain"]}` {
		t.Errorf("categories = %s", got)
	}
	res := call(t, reg, registry.Read, "log", ``)
	if got := asJSON(res["items"]); got != `[{"level":"critical","message":"Disk is full","time":"2026-12-05T01:00:00Z"},{"level":"warning","message":"File error alert. Torrent: \"Example Show S01\". Reason: Permission denied","time":"2026-12-05T00:00:00Z"}]` {
		t.Errorf("log = %s", got)
	}
	if got := field(call(t, reg, registry.Read, "log", `{"filter": "example show"}`), "level"); got != `"warning"` {
		t.Errorf("filtered log = %s", got)
	}
}

func TestAdd(t *testing.T) {
	reg, fake := setup(t)
	const magnet = "magnet:?xt=urn:btih:ZOCMZQIPFFW7OLLMIC5HUB6BPCSDEOQU&dn=Nosferatu"
	res := call(t, reg, registry.Write, "add", `{"urls": ["`+magnet+`"], "category": "radarr", "tags": ["public-domain", "keep"], "stopped": true}`)
	if res["added"] != float64(1) || asJSON(res["hashes"]) != `["aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"]` {
		t.Errorf("add = %v", res)
	}
	form, _ := url.ParseQuery(strings.TrimPrefix(fake.requests[0], "/torrents/add "))
	if form.Get("urls") != magnet || form.Get("category") != "radarr" || form.Get("tags") != "public-domain,keep" ||
		form.Get("stopped") != "true" || form.Get("paused") != "true" || form.Has("savepath") || form.Has("sequentialDownload") {
		t.Errorf("add form = %v", form)
	}

	if got := callErr(t, reg, registry.Write, "add", `{"urls": ["magnet:?xt=urn:btih:`+hashMoon+`"]}`); !strings.Contains(got, "already in the list") {
		t.Errorf("duplicate error = %s", got)
	}
	if got := callErr(t, reg, registry.Write, "add", `{"urls": ["Nosferatu"]}`); !strings.Contains(got, "is not a magnet link") {
		t.Errorf("bad url error = %s", got)
	}
	if got := callErr(t, reg, registry.Write, "add", `{"urls": ["`+magnet+`"], "category": "movies"}`); !strings.Contains(got, `no category "movies". Categories: lidarr, radarr, sonarr`) {
		t.Errorf("bad category error = %s", got)
	}
	if got := callErr(t, reg, registry.Write, "add", `{"urls": []}`); !strings.Contains(got, "at least one") {
		t.Errorf("empty urls error = %s", got)
	}
}

func TestAddBefore52(t *testing.T) {
	fake := &fakeQbit{v4: true}
	reg := setupWith(t, fake, config.Service{APIKey: "qbt_key"})
	res := call(t, reg, registry.Write, "add", `{"urls": ["magnet:?xt=urn:btih:ZOCMZQIPFFW7OLLMIC5HUB6BPCSDEOQU", "magnet:?xt=urn:btih:`+strings.ToUpper(hashMoon)+`", "https://example.org/file.torrent"], "save_path": "/downloads/x", "sequential": true}`)
	if res["added"] != float64(3) || asJSON(res["hashes"]) != `["cb84ccc10f296df72d6c40ba7a07c178a4323a14","`+hashMoon+`"]` {
		t.Errorf("add = %v", res)
	}
	form, _ := url.ParseQuery(strings.TrimPrefix(fake.requests[0], "/torrents/add "))
	if form.Get("savepath") != "/downloads/x" || form.Get("sequentialDownload") != "true" || len(strings.Split(form.Get("urls"), "\n")) != 3 {
		t.Errorf("add form = %v", form)
	}
}

func TestStopStart(t *testing.T) {
	for _, v4 := range []bool{false, true} {
		fake := &fakeQbit{v4: v4}
		reg := setupWith(t, fake, config.Service{APIKey: "qbt_key"})
		if res := call(t, reg, registry.Write, "stop", `{"hashes": ["`+hashNosferatu+`", "`+hashTrain+`"]}`); res["stopped"] != float64(2) {
			t.Errorf("stop = %v", res)
		}
		if res := call(t, reg, registry.Write, "start", `{"all": true}`); res["started"] != "all" {
			t.Errorf("start = %v", res)
		}
		want := "/torrents/stop hashes=" + hashNosferatu + "%7C" + hashTrain + ",/torrents/start hashes=all"
		if v4 {
			want = "/torrents/stop hashes=" + hashNosferatu + "%7C" + hashTrain + ",/torrents/pause hashes=" + hashNosferatu + "%7C" + hashTrain +
				",/torrents/start hashes=all,/torrents/resume hashes=all"
		}
		if got := strings.Join(fake.requests, ","); got != want {
			t.Errorf("v4=%v requests = %s", v4, got)
		}
	}

	reg, _ := setup(t)
	if got := callErr(t, reg, registry.Write, "stop", `{}`); !strings.Contains(got, "at least one hash") {
		t.Errorf("no hashes error = %s", got)
	}
	if got := callErr(t, reg, registry.Write, "stop", `{"all": true, "hashes": ["`+hashTrain+`"]}`); !strings.Contains(got, "not both") {
		t.Errorf("both error = %s", got)
	}
}

func TestOtherWrites(t *testing.T) {
	reg, fake := setup(t)
	call(t, reg, registry.Write, "remove", `{"hashes": ["`+hashTrain+`"]}`)
	call(t, reg, registry.Write, "remove", `{"hashes": ["`+hashShow+`"], "delete_files": true}`)
	call(t, reg, registry.Write, "recheck", `{"hashes": ["`+hashShow+`"]}`)
	call(t, reg, registry.Write, "reannounce", `{"hashes": ["`+hashRag+`"]}`)
	call(t, reg, registry.Write, "category", `{"hashes": ["`+hashTrain+`"], "category": "radarr"}`)
	call(t, reg, registry.Write, "category", `{"hashes": ["`+hashTrain+`"], "category": ""}`)
	call(t, reg, registry.Write, "tags", `{"hashes": ["`+hashMoon+`"], "add": ["keep", "seed"], "remove": ["public-domain"]}`)
	call(t, reg, registry.Write, "file_priority", `{"hash": "`+hashNosferatu+`", "files": [1, 2], "priority": "skip"}`)
	want := []string{
		"/torrents/delete deleteFiles=false&hashes=" + hashTrain,
		"/torrents/delete deleteFiles=true&hashes=" + hashShow,
		"/torrents/recheck hashes=" + hashShow,
		"/torrents/reannounce hashes=" + hashRag,
		"/torrents/setCategory category=radarr&hashes=" + hashTrain,
		"/torrents/setCategory category=&hashes=" + hashTrain,
		"/torrents/addTags hashes=" + hashMoon + "&tags=keep%2Cseed",
		"/torrents/removeTags hashes=" + hashMoon + "&tags=public-domain",
		"/torrents/filePrio hash=" + hashNosferatu + "&id=1%7C2&priority=0",
	}
	if got := strings.Join(fake.requests, "\n"); got != strings.Join(want, "\n") {
		t.Errorf("requests:\n%s\nwant:\n%s", got, strings.Join(want, "\n"))
	}

	if got := callErr(t, reg, registry.Write, "category", `{"hashes": ["`+hashTrain+`"], "category": "movies"}`); !strings.Contains(got, `no category "movies"`) {
		t.Errorf("bad category error = %s", got)
	}
	if got := callErr(t, reg, registry.Write, "tags", `{"hashes": ["`+hashTrain+`"]}`); !strings.Contains(got, "set \"add\"") {
		t.Errorf("tags error = %s", got)
	}
	if got := callErr(t, reg, registry.Write, "file_priority", `{"hash": "`+hashRag+`", "files": [0], "priority": "high"}`); !strings.Contains(got, "metadata has not yet downloaded") {
		t.Errorf("file_priority error = %s", got)
	}
	if got := callErr(t, reg, registry.Write, "file_priority", `{"hash": "`+hashNosferatu+`", "files": [0], "priority": "low"}`); !strings.Contains(got, "must be one of") {
		t.Errorf("priority error = %s", got)
	}
}

func TestSpeedLimits(t *testing.T) {
	reg, fake := setup(t)
	res := call(t, reg, registry.Write, "speed_limits", `{"download": 500, "upload": 0, "alternative": "on"}`)
	if asJSON(res) != `{"alternative_limits":true,"download_limit":"500.0 KB/s","upload_limit":"unlimited"}` {
		t.Errorf("speed_limits = %v", res)
	}
	// Already on: no second toggle.
	call(t, reg, registry.Write, "speed_limits", `{"alternative": "on"}`)
	want := "/transfer/setDownloadLimit limit=512000,/transfer/setUploadLimit limit=0,/transfer/toggleSpeedLimitsMode "
	if got := strings.Join(fake.requests, ","); got != want {
		t.Errorf("requests = %s", got)
	}
	if got := callErr(t, reg, registry.Write, "speed_limits", `{}`); !strings.Contains(got, "set \"download\"") {
		t.Errorf("empty error = %s", got)
	}
}

func TestLogin(t *testing.T) {
	fake := &fakeQbit{}
	reg := setupWith(t, fake, config.Service{Username: "admin", Password: "secret-pass"})
	call(t, reg, registry.Read, "categories", ``)
	call(t, reg, registry.Read, "categories", ``)
	if fake.logins != 1 {
		t.Errorf("logins = %d, want 1", fake.logins)
	}
	// qBittorrent restarted: the session is gone, so the client logs in again.
	fake.session = "expired"
	call(t, reg, registry.Read, "categories", ``)
	if fake.logins != 2 {
		t.Errorf("logins = %d, want 2", fake.logins)
	}

	bad := setupWith(t, &fakeQbit{}, config.Service{Username: "admin", Password: "wrong-pass"})
	got := callErr(t, bad, registry.Read, "status", ``)
	if !strings.Contains(got, "check the username and password") || strings.Contains(got, "wrong-pass") {
		t.Errorf("bad login error = %s", got)
	}
}

func TestUnauthorized(t *testing.T) {
	for key, want := range map[string]string{
		"qbt_wrong": "check the API key",
		"":          "set api_key",
	} {
		reg := setupWith(t, &fakeQbit{}, config.Service{APIKey: key})
		if got := callErr(t, reg, registry.Read, "status", ``); !strings.Contains(got, want) {
			t.Errorf("key %q: error = %s", key, got)
		}
	}
}

func TestHelpers(t *testing.T) {
	for in, want := range map[int64]string{0: "", 59: "59s", 3600: "1h", 3700: "1h 1m", 200000: "2d 7h", infiniteETA: ""} {
		if got := duration(in); got != want {
			t.Errorf("duration(%d) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[int64]string{512: "512 B", 1536: "1.5 KB", 5 << 30: "5.0 GB"} {
		if got := size(in); got != want {
			t.Errorf("size(%d) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{
		"udp://tracker.example.org:1337":                 "udp://tracker.example.org:1337",
		"udp://tracker.example.org:1337/announce":        "udp://tracker.example.org:1337/announce",
		"https://private.example.net/announce?passkey=x": "https://private.example.net/…",
		"https://private.example.net/x1y2/announce":      "https://private.example.net/…",
	} {
		if got := redactTracker(in); got != want {
			t.Errorf("redactTracker(%q) = %q, want %q", in, got, want)
		}
	}
	if got := magnetHash("magnet:?dn=x&xt=urn:btmh:1220" + strings.Repeat("ab", 32)); got != strings.Repeat("ab", 32) {
		t.Errorf("v2 magnet hash = %q", got)
	}
}
