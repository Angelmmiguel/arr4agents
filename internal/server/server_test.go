package server

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Angelmmiguel/arr4agents/guides"
	"github.com/Angelmmiguel/arr4agents/internal/registry"
)

type lookupArgs struct {
	Term string `json:"term" required:"true" help:"title"`
}

type addArgs struct {
	ID int `json:"id" required:"true"`
}

func testServer(readOnly bool) *Server {
	svc := &registry.Service{
		Name:     "radarr",
		Summary:  "movies",
		ReadOnly: readOnly,
		Actions: []registry.Action{
			registry.NewAction("lookup", "Find movies", registry.Read, func(_ context.Context, a lookupArgs) (any, error) {
				return map[string]string{"found": a.Term}, nil
			}),
			registry.NewAction("add", "Add a movie", registry.Write, func(_ context.Context, a addArgs) (any, error) {
				return map[string]int{"added": a.ID}, nil
			}),
		},
	}
	gs := []guides.Guide{
		{Name: "add-movie", Service: "radarr", Summary: "Add a movie", Requires: []string{"radarr"}, Body: "Steps to add"},
		{Name: "requests", Service: guides.Common, Summary: "Requests", Requires: []string{"radarr", "seerr"}, Body: "Needs seerr"},
		{Name: "everything", Service: guides.Common, Summary: "All services", Requires: []string{"radarr"}, Body: "Cross-service"},
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return New(registry.New(svc), gs, "test", logger)
}

func connect(t *testing.T, s *Server) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	st, ct := mcp.NewInMemoryTransports()
	ss, err := s.MCP().Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ss.Close() })
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func callTool(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) (string, bool) {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String(), res.IsError
}

func toolNames(t *testing.T, cs *mcp.ClientSession) []string {
	t.Helper()
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
	}
	return names
}

func TestTools(t *testing.T) {
	if got := strings.Join(toolNames(t, connect(t, testServer(false))), ","); got != "do,help,query" {
		t.Errorf("tools = %s", got)
	}
	if got := strings.Join(toolNames(t, connect(t, testServer(true))), ","); got != "help,query" {
		t.Errorf("read-only tools = %s", got)
	}
}

func TestInstructions(t *testing.T) {
	cs := connect(t, testServer(true))
	ins := cs.InitializeResult().Instructions
	if !strings.Contains(ins, "- radarr: movies (read-only)") {
		t.Errorf("instructions = %s", ins)
	}
}

func TestHelp(t *testing.T) {
	cs := connect(t, testServer(false))
	tests := []struct {
		args    map[string]any
		isError bool
		want    []string
		notWant []string
	}{
		{nil, false, []string{"radarr: movies", "everything: All services"}, []string{"requests"}},
		{map[string]any{"service": "radarr"}, false, []string{
			"query actions (call with the query tool):", "lookup: Find movies", "- term (string, required): title",
			"do actions (call with the do tool):", "add: Add a movie",
			"add-movie: Add a movie", "everything: All services",
		}, []string{"requests"}},
		{map[string]any{"service": "radarr", "topic": "add-movie"}, false, []string{"# Add a movie", "Steps to add"}, nil},
		{map[string]any{"service": "radarr", "topic": "everything"}, false, []string{"Cross-service"}, nil},
		{map[string]any{"topic": "everything"}, false, []string{"Cross-service"}, nil},
		{map[string]any{"service": "radarr", "topic": "add"}, true, []string{`"add" is an action, not a guide`, `do radarr add {"id": int}`}, nil},
		{map[string]any{"service": "radarr", "topic": "add-movi"}, true, []string{`did you mean "add-movie"?`}, nil},
		{map[string]any{"service": "radarr", "topic": "requests"}, true, []string{"unknown guide"}, nil},
		{map[string]any{"service": "sonarr"}, true, []string{`unknown service "sonarr"`, "configured services: radarr"}, nil},
	}
	for _, tt := range tests {
		text, isErr := callTool(t, cs, "help", tt.args)
		if isErr != tt.isError {
			t.Errorf("help %v: isError = %v\n%s", tt.args, isErr, text)
		}
		for _, w := range tt.want {
			if !strings.Contains(text, w) {
				t.Errorf("help %v:\n%s\ndoes not contain %q", tt.args, text, w)
			}
		}
		for _, w := range tt.notWant {
			if strings.Contains(text, w) {
				t.Errorf("help %v:\n%s\nshould not contain %q", tt.args, text, w)
			}
		}
	}
}

func TestHelpReadOnly(t *testing.T) {
	cs := connect(t, testServer(true))
	text, _ := callTool(t, cs, "help", map[string]any{"service": "radarr"})
	if !strings.Contains(text, "radarr is read-only: the do tool is disabled") || strings.Contains(text, "add: Add a movie") {
		t.Errorf("help = %s", text)
	}
}

func TestQueryAndDo(t *testing.T) {
	cs := connect(t, testServer(false))

	text, isErr := callTool(t, cs, "query", map[string]any{"service": "radarr", "action": "lookup", "args": map[string]any{"term": "nosferatu"}})
	if isErr || text != `{"found":"nosferatu"}` {
		t.Errorf("query = %s (error %v)", text, isErr)
	}
	text, isErr = callTool(t, cs, "do", map[string]any{"service": "radarr", "action": "add", "args": map[string]any{"id": 7}})
	if isErr || text != `{"added":7}` {
		t.Errorf("do = %s (error %v)", text, isErr)
	}

	text, isErr = callTool(t, cs, "query", map[string]any{"service": "radarr", "action": "add", "args": map[string]any{"id": 7}})
	if !isErr || !strings.Contains(text, "must be called with the do tool") {
		t.Errorf("query add = %s", text)
	}
	text, isErr = callTool(t, cs, "query", map[string]any{"service": "radarr", "action": "lookup"})
	if !isErr || !strings.Contains(text, `missing required arg "term"`) || !strings.Contains(text, `usage: query radarr lookup {"term": string}`) {
		t.Errorf("query without args = %s", text)
	}
}

func TestHTTPAuth(t *testing.T) {
	srv := httptest.NewServer(testServer(false).Handler("s3cret"))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/healthz")
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("healthz: %v %v", resp, err)
	}
	_ = resp.Body.Close()

	for _, header := range []string{"", "Bearer wrong", "s3cret", "Basic s3cret"} {
		req, _ := http.NewRequest(http.MethodPost, srv.URL+MCPPath, strings.NewReader(`{}`))
		if header != "" {
			req.Header.Set("Authorization", header)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("auth %q: status %d", header, resp.StatusCode)
		}
	}

	// A real client with the token can list the tools.
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	transport := &mcp.StreamableClientTransport{
		Endpoint:   srv.URL + MCPPath,
		HTTPClient: &http.Client{Transport: bearer{"s3cret"}},
	}
	cs, err := client.Connect(context.Background(), transport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cs.Close() }()
	if got := strings.Join(toolNames(t, cs), ","); got != "do,help,query" {
		t.Errorf("tools over http = %s", got)
	}
}

func TestHTTPNoToken(t *testing.T) {
	srv := httptest.NewServer(testServer(true).Handler(""))
	defer srv.Close()

	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	cs, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{Endpoint: srv.URL + MCPPath}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cs.Close() }()
	if got := strings.Join(toolNames(t, cs), ","); got != "help,query" {
		t.Errorf("tools without a token = %s", got)
	}
}

type bearer struct{ token string }

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	return http.DefaultTransport.RoundTrip(r)
}
