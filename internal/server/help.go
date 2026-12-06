package server

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Angelmmiguel/arr4agents/guides"
	"github.com/Angelmmiguel/arr4agents/internal/registry"
)

func (s *Server) help(_ context.Context, _ *mcp.CallToolRequest, in helpInput) (*mcp.CallToolResult, any, error) {
	var (
		text string
		err  error
	)
	switch {
	case in.Service == "" && in.Topic == "":
		text = s.overview()
	case in.Service == "":
		text, err = s.guide(guides.Common, in.Topic)
	default:
		var svc *registry.Service
		svc, err = s.reg.Service(in.Service)
		if err != nil {
			break
		}
		if in.Topic == "" {
			text = s.serviceHelp(svc)
		} else {
			text, err = s.serviceTopic(svc, in.Topic)
		}
	}
	if err != nil {
		return nil, nil, fmt.Errorf("error: %w", err)
	}
	return textResult(text), nil, nil
}

func (s *Server) overview() string {
	var b strings.Builder
	b.WriteString("services:\n")
	for _, svc := range s.reg.Services() {
		fmt.Fprintf(&b, "  %s: %s", svc.Name, svc.Summary)
		if svc.ReadOnly {
			b.WriteString(" (read-only)")
		}
		b.WriteString("\n")
	}
	b.WriteString("\nCall help with a service to see its actions and guides.\n")
	if common := s.available(guides.Common); len(common) > 0 {
		b.WriteString("\nguides spanning several services (read with help and topic only):\n")
		writeGuides(&b, common)
	}
	return b.String()
}

func (s *Server) serviceHelp(svc *registry.Service) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %s\n", svc.Name, svc.Summary)

	for _, kind := range []registry.Kind{registry.Read, registry.Write} {
		actions := svc.Available(kind)
		if kind == registry.Write && svc.ReadOnly {
			fmt.Fprintf(&b, "\n%s is read-only: the do tool is disabled for it.\n", svc.Name)
			continue
		}
		if len(actions) == 0 {
			continue
		}
		fmt.Fprintf(&b, "\n%s actions (call with the %s tool):\n", kind.Tool(), kind.Tool())
		for _, a := range actions {
			fmt.Fprintf(&b, "  %s: %s\n", a.Name, a.Summary)
			for _, line := range a.Signature() {
				fmt.Fprintf(&b, "    - %s\n", line)
			}
		}
	}

	gs := append(s.available(svc.Name), s.commonFor(svc.Name)...)
	if len(gs) > 0 {
		fmt.Fprintf(&b, "\nguides (read with help, service %q and the guide name as topic):\n", svc.Name)
		writeGuides(&b, gs)
	}
	return b.String()
}

func (s *Server) serviceTopic(svc *registry.Service, topic string) (string, error) {
	text, err := s.guide(svc.Name, topic)
	if err == nil {
		return text, nil
	}
	if text, cerr := s.guide(guides.Common, topic); cerr == nil {
		return text, nil
	}
	if a, ok := svc.Action(topic); ok {
		return "", fmt.Errorf("%q is an action, not a guide. Its usage is: %s. Call help with only the service to see all its args", topic, a.Usage(svc.Name))
	}
	return "", err
}

// guide returns one guide from a directory (a service name or common).
func (s *Server) guide(dir, name string) (string, error) {
	available := s.available(dir)
	if dir != guides.Common {
		available = append(available, s.commonFor(dir)...)
	}
	for _, g := range available {
		if g.Name == name && (g.Service == dir || g.Service == guides.Common) {
			return fmt.Sprintf("# %s\n\n%s\n", g.Summary, g.Body), nil
		}
	}

	names := make([]string, 0, len(available))
	for _, g := range available {
		names = append(names, g.Name)
	}
	msg := fmt.Sprintf("unknown guide %q.", name)
	if sug := registry.Suggest(name, names); sug != "" {
		msg = fmt.Sprintf("unknown guide %q, did you mean %q?", name, sug)
	}
	if len(names) == 0 {
		return "", errors.New(msg + " There are no guides here")
	}
	return "", fmt.Errorf("%s Available guides: %s", msg, strings.Join(names, ", "))
}

// available returns the guides in a directory whose required services are
// all configured.
func (s *Server) available(dir string) []guides.Guide {
	configured := s.reg.Names()
	var out []guides.Guide
	for _, g := range s.guides {
		if g.Service != dir {
			continue
		}
		ok := true
		for _, r := range g.Requires {
			if !slices.Contains(configured, r) {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, g)
		}
	}
	return out
}

// commonFor returns the available common guides that involve a service.
func (s *Server) commonFor(service string) []guides.Guide {
	var out []guides.Guide
	for _, g := range s.available(guides.Common) {
		if slices.Contains(g.Requires, service) {
			out = append(out, g)
		}
	}
	return out
}

func writeGuides(b *strings.Builder, gs []guides.Guide) {
	for _, g := range gs {
		fmt.Fprintf(b, "  %s: %s\n", g.Name, g.Summary)
	}
}
