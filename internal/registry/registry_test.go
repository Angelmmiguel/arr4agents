package registry

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

type addArgs struct {
	TMDBID  int      `json:"tmdb_id" required:"true" help:"TMDB id"`
	Search  bool     `json:"search" default:"true"`
	Profile string   `json:"profile" default:"any"`
	Mode    string   `json:"mode" enum:"fast,slow" default:"fast"`
	Tags    []string `json:"tags" enum:"a,b"`
}

func testRegistry(readOnly bool) (*Registry, *addArgs) {
	got := &addArgs{}
	svc := &Service{
		Name:     "radarr",
		ReadOnly: readOnly,
		Actions: []Action{
			NewAction("lookup", "Find movies", Read, func(_ context.Context, a struct {
				Term string `json:"term" required:"true"`
			}) (any, error) {
				return []string{a.Term}, nil
			}),
			NewAction("add", "Add a movie", Write, func(_ context.Context, a addArgs) (any, error) {
				*got = a
				return "ok", nil
			}),
			NewAction("fail", "Always fails", Read, func(context.Context, struct{}) (any, error) {
				return nil, errors.New("upstream down")
			}),
		},
	}
	return New(svc), got
}

func TestDispatchAppliesDefaults(t *testing.T) {
	r, got := testRegistry(false)
	out, err := r.Dispatch(context.Background(), Write, "radarr", "add", json.RawMessage(`{"tmdb_id": 42, "tags": ["b"]}`))
	if err != nil {
		t.Fatal(err)
	}
	if out != "ok" {
		t.Errorf("out = %v", out)
	}
	want := addArgs{TMDBID: 42, Search: true, Profile: "any", Mode: "fast", Tags: []string{"b"}}
	if got.TMDBID != want.TMDBID || got.Search != want.Search || got.Profile != want.Profile || got.Mode != want.Mode || len(got.Tags) != 1 {
		t.Errorf("args = %+v, want %+v", *got, want)
	}
}

func TestDispatchErrors(t *testing.T) {
	tests := []struct {
		name            string
		readOnly        bool
		kind            Kind
		service, action string
		args            string
		want            []string
	}{
		{"unknown service", false, Read, "radar", "lookup", ``, []string{`unknown service "radar", did you mean "radarr"?`, "configured services: radarr"}},
		{"unknown action", false, Read, "radarr", "lokup", ``, []string{`unknown action "lokup" for radarr, did you mean "lookup"?`, "query actions: lookup, fail", "hint: call help"}},
		{"wrong tool", false, Read, "radarr", "add", `{}`, []string{`must be called with the do tool`, `usage: do radarr add {"tmdb_id": int, "search"?: bool`}},
		{"read only", true, Write, "radarr", "add", `{"tmdb_id": 1}`, []string{"radarr is read-only"}},
		{"read only via query", true, Read, "radarr", "add", `{"tmdb_id": 1}`, []string{`changes data, but radarr is read-only`}},
		{"missing required", false, Write, "radarr", "add", `{}`, []string{`radarr add: missing required arg "tmdb_id"`, "usage: do radarr add"}},
		{"unknown arg", false, Write, "radarr", "add", `{"tmdb_id": 1, "serch": true}`, []string{`unknown arg "serch", did you mean "search"?`}},
		{"wrong type", false, Write, "radarr", "add", `{"tmdb_id": "abc"}`, []string{`arg "tmdb_id" must be int, got "abc"`}},
		{"bad enum", false, Write, "radarr", "add", `{"tmdb_id": 1, "mode": "turbo"}`, []string{`arg "mode" must be one of fast|slow, got "turbo"`}},
		{"bad enum slice", false, Write, "radarr", "add", `{"tmdb_id": 1, "tags": ["c"]}`, []string{`arg "tags" must be one of a|b, got "c"`}},
		{"not an object", false, Read, "radarr", "lookup", `["x"]`, []string{"args must be a JSON object"}},
		{"run error", false, Read, "radarr", "fail", ``, []string{"error: radarr fail: upstream down"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, _ := testRegistry(tt.readOnly)
			_, err := r.Dispatch(context.Background(), tt.kind, tt.service, tt.action, json.RawMessage(tt.args))
			if err == nil {
				t.Fatal("expected error")
			}
			for _, w := range tt.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error:\n%s\ndoes not contain %q", err, w)
				}
			}
		})
	}
}

func TestSignature(t *testing.T) {
	r, _ := testRegistry(false)
	a, _ := r.Services()[0].Action("add")
	got := strings.Join(a.Signature(), "\n")
	want := `tmdb_id (int, required): TMDB id
search (bool, default true)
profile (string, default "any")
mode (one of fast|slow, default "fast")
tags (one of a|b)`
	if got != want {
		t.Errorf("signature:\n%s\nwant:\n%s", got, want)
	}
}

func TestAvailable(t *testing.T) {
	r, _ := testRegistry(true)
	svc := r.Services()[0]
	if len(svc.Available(Write)) != 0 {
		t.Error("read-only service exposes write actions")
	}
	if len(svc.Available(Read)) != 2 {
		t.Error("read actions missing")
	}
	if r.HasWrite() {
		t.Error("HasWrite should be false")
	}
}

func TestNewPanicsOnBadDeclaration(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("expected panic")
		}
	}()
	NewAction("bad", "", Read, func(context.Context, struct {
		X map[string]int `json:"x"`
	}) (any, error) {
		return nil, nil
	})
}

func TestSuggest(t *testing.T) {
	cases := map[string]string{"lokup": "lookup", "queu": "queue", "status": "status", "zzzzzz": ""}
	for in, want := range cases {
		if got := Suggest(in, []string{"lookup", "queue", "status"}); got != want {
			t.Errorf("Suggest(%q) = %q, want %q", in, got, want)
		}
	}
}
