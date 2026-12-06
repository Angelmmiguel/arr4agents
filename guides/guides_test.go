package guides

import (
	"testing"
	"testing/fstest"
)

func TestLoadEmbedded(t *testing.T) {
	gs, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(gs) == 0 {
		t.Fatal("no guides embedded")
	}
	for _, g := range gs {
		if g.Body == "" {
			t.Errorf("guide %s/%s is empty", g.Service, g.Name)
		}
	}
}

func TestParse(t *testing.T) {
	fsys := fstest.MapFS{
		"common/requests.md": {Data: []byte("---\nsummary: Request media\nrequires: [radarr, seerr]\n---\n\nBody\n")},
		"radarr/add.md":      {Data: []byte("---\nsummary: Add\n---\nSteps")},
	}
	gs, err := load(fsys)
	if err != nil {
		t.Fatal(err)
	}
	if len(gs) != 2 {
		t.Fatalf("got %d guides", len(gs))
	}
	c := gs[0]
	if c.Name != "requests" || c.Service != Common || len(c.Requires) != 2 || c.Requires[1] != "seerr" || c.Body != "Body" {
		t.Errorf("common guide = %+v", c)
	}
	r := gs[1]
	if len(r.Requires) != 1 || r.Requires[0] != "radarr" {
		t.Errorf("service guide requires = %v", r.Requires)
	}
}

func TestParseErrors(t *testing.T) {
	for _, content := range []string{
		"no front matter",
		"---\nsummary: x\n",
		"---\nrequires: [a]\n---\nbody",
		"---\nsummary: x\ntitle: y\n---\nbody",
	} {
		if _, err := parse(content); err == nil {
			t.Errorf("parse(%q) should fail", content)
		}
	}
}
