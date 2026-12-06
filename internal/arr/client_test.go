package arr

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestClientRequest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/radarr/api/v3/movie" || r.URL.Query().Get("tmdbId") != "1" {
			t.Errorf("unexpected request %s", r.URL)
		}
		if r.Header.Get("X-Api-Key") != "supersecret" || r.Header.Get("User-Agent") != "test/1" {
			t.Errorf("headers = %v", r.Header)
		}
		if r.Method == http.MethodPost {
			var body map[string]int
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["a"] != 1 {
				t.Errorf("body = %v", body)
			}
		}
		_, _ = w.Write([]byte(`[{"id": 7}]`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL+"/radarr/", "/api/v3", "supersecret", "test/1", time.Second)
	var out []struct{ ID int }
	if err := c.Get(context.Background(), "/movie", url.Values{"tmdbId": {"1"}}, &out); err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != 7 {
		t.Errorf("out = %v", out)
	}
	if err := c.Post(context.Background(), "/movie", url.Values{"tmdbId": {"1"}}, map[string]int{"a": 1}, nil); err != nil {
		t.Fatal(err)
	}
}

func TestClientErrors(t *testing.T) {
	tests := []struct {
		status int
		body   string
		want   string
	}{
		{401, `{"message":"Unauthorized"}`, "HTTP 401: unauthorized: check the API key"},
		{404, `{"message":"NotFound"}`, "HTTP 404: NotFound"},
		{400, `[{"propertyName":"Path","errorMessage":"Path is already configured"}]`, "HTTP 400: Path: Path is already configured"},
		{500, `<html>oops</html>`, "HTTP 500: Internal Server Error"},
		{500, `boom with supersecret inside`, "HTTP 500: boom with <redacted> inside"},
	}
	for _, tt := range tests {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(tt.status)
			_, _ = w.Write([]byte(tt.body))
		}))
		c := NewClient(srv.URL, "/api/v3", "supersecret", "", time.Second)
		err := c.Get(context.Background(), "/x", nil, nil)
		srv.Close()
		if err == nil || err.Error() != tt.want {
			t.Errorf("status %d: err = %v, want %q", tt.status, err, tt.want)
		}
	}
}

func TestClientUnreachable(t *testing.T) {
	c := NewClient("http://127.0.0.1:1", "/api/v3", "supersecret", "", time.Second)
	err := c.Get(context.Background(), "/x", nil, nil)
	if err == nil || !strings.Contains(err.Error(), "cannot reach the service") {
		t.Errorf("err = %v", err)
	}
}

func TestPaginate(t *testing.T) {
	items := []int{1, 2, 3, 4, 5}
	p := Paginate(items, 0, 2)
	if p.Total != 5 || len(p.Items) != 2 || p.NextOffset != 2 {
		t.Errorf("page = %+v", p)
	}
	p = Paginate(items, 4, 2)
	if len(p.Items) != 1 || p.NextOffset != 0 {
		t.Errorf("last page = %+v", p)
	}
	p = Paginate(items, 10, 2)
	if len(p.Items) != 0 || p.Items == nil {
		t.Errorf("past end = %+v", p)
	}
}

func TestGB(t *testing.T) {
	if got := GB(5 << 30); got != 5 {
		t.Errorf("GB = %v", got)
	}
	if got := GB(1536 << 20); got != 1.5 {
		t.Errorf("GB = %v", got)
	}
}
