// Package server exposes the registry through the MCP tools help, query and
// do, over stdio or Streamable HTTP.
package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Angelmmiguel/arr4agents/guides"
	"github.com/Angelmmiguel/arr4agents/internal/registry"
)

// Name of the MCP server implementation.
const Name = "arr4agents"

// Server is the arr4agents MCP server.
type Server struct {
	reg    *registry.Registry
	guides []guides.Guide
	mcp    *mcp.Server
	logger *slog.Logger
}

type helpInput struct {
	Service string `json:"service,omitempty" jsonschema:"service name. Omit to list the configured services"`
	Topic   string `json:"topic,omitempty" jsonschema:"name of a guide listed by help for the service"`
}

type callInput struct {
	Service string         `json:"service" jsonschema:"service name, e.g. radarr"`
	Action  string         `json:"action" jsonschema:"action name, as listed by help for the service"`
	Args    map[string]any `json:"args,omitempty" jsonschema:"arguments of the action, as listed by help"`
}

// New builds the MCP server for the given registry and guides.
func New(reg *registry.Registry, gs []guides.Guide, version string, logger *slog.Logger) *Server {
	s := &Server{reg: reg, guides: gs, logger: logger}

	s.mcp = mcp.NewServer(&mcp.Implementation{
		Name:    Name,
		Title:   "arr4agents",
		Version: version,
	}, &mcp.ServerOptions{
		Instructions: s.instructions(),
		Logger:       logger,
	})

	services := s.servicesLine()
	mcp.AddTool(s.mcp, &mcp.Tool{
		Name: "help",
		Description: "Discover what you can do with the *arr services. " + services +
			" Call help with a service to get its actions, their args, and its guides. " +
			"Call it with a service and a topic to read a guide for a multi-step task.",
		Annotations: &mcp.ToolAnnotations{Title: "Help", ReadOnlyHint: true, OpenWorldHint: ptr(false)},
	}, s.help)

	mcp.AddTool(s.mcp, &mcp.Tool{
		Name: "query",
		Description: "Run a read-only action on a service: search, list, inspect. Never changes anything. " + services +
			` Get the actions and their args with help first. Example: {"service": "radarr", "action": "lookup", "args": {"term": "nosferatu"}}`,
		Annotations: &mcp.ToolAnnotations{Title: "Query", ReadOnlyHint: true, OpenWorldHint: ptr(true)},
	}, s.call(registry.Read))

	if reg.HasWrite() {
		mcp.AddTool(s.mcp, &mcp.Tool{
			Name: "do",
			Description: "Run an action that changes a service: add, remove, search for downloads, etc. " + services +
				` Get the actions and their args with help first. Example: {"service": "radarr", "action": "add", "args": {"tmdb_id": 653}}`,
			Annotations: &mcp.ToolAnnotations{Title: "Do", DestructiveHint: ptr(true), OpenWorldHint: ptr(true)},
		}, s.call(registry.Write))
	}

	return s
}

func ptr[T any](v T) *T { return &v }

// MCP returns the underlying MCP server.
func (s *Server) MCP() *mcp.Server { return s.mcp }

func (s *Server) servicesLine() string {
	parts := make([]string, 0, len(s.reg.Services()))
	for _, svc := range s.reg.Services() {
		parts = append(parts, svc.Name)
	}
	return "Configured services: " + strings.Join(parts, ", ") + "."
}

func (s *Server) instructions() string {
	var b strings.Builder
	b.WriteString("arr4agents manages a self-hosted *arr media stack.\n\nConfigured services:\n")
	for _, svc := range s.reg.Services() {
		fmt.Fprintf(&b, "- %s: %s", svc.Name, svc.Summary)
		if svc.ReadOnly {
			b.WriteString(" (read-only)")
		}
		b.WriteString("\n")
	}
	b.WriteString("\nWorkflow: call help with a service to learn its actions and args, ")
	b.WriteString("then use query for read-only actions and do for actions that change something. ")
	b.WriteString("Guides listed by help explain multi-step tasks; read them before doing something new.")
	return b.String()
}

func textResult(text string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}
}

func (s *Server) call(kind registry.Kind) mcp.ToolHandlerFor[callInput, any] {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in callInput) (*mcp.CallToolResult, any, error) {
		var raw json.RawMessage
		if in.Args != nil {
			b, err := json.Marshal(in.Args)
			if err != nil {
				return nil, nil, fmt.Errorf("error: invalid args: %w", err)
			}
			raw = b
		}

		log := s.logger.With("tool", kind.Tool(), "service", in.Service, "action", in.Action)
		out, err := s.reg.Dispatch(ctx, kind, in.Service, in.Action, raw)
		if err != nil {
			log.Info("call failed", "error", err)
			return nil, nil, err
		}
		log.Debug("call succeeded")

		b, err := json.Marshal(out)
		if err != nil {
			return nil, nil, fmt.Errorf("error: encoding result: %w", err)
		}
		return textResult(string(b)), nil, nil
	}
}
