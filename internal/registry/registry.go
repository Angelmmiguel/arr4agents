package registry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Service groups the actions of one configured *arr service.
type Service struct {
	Name     string
	Summary  string
	ReadOnly bool
	Actions  []Action
	// Check verifies the service is reachable. Optional.
	Check func(ctx context.Context) error
}

// Available returns the actions of the given kind that can be used. Write
// actions are hidden when the service is read-only.
func (s *Service) Available(kind Kind) []Action {
	if kind == Write && s.ReadOnly {
		return nil
	}
	var out []Action
	for _, a := range s.Actions {
		if a.Kind == kind {
			out = append(out, a)
		}
	}
	return out
}

// Action returns the action with the given name, whatever its kind.
func (s *Service) Action(name string) (*Action, bool) {
	for i := range s.Actions {
		if s.Actions[i].Name == name {
			return &s.Actions[i], true
		}
	}
	return nil, false
}

// Registry holds the configured services, in a stable order.
type Registry struct {
	services []*Service
}

// New creates a registry. Services are listed in the given order.
func New(services ...*Service) *Registry {
	return &Registry{services: services}
}

// Services returns all services.
func (r *Registry) Services() []*Service { return r.services }

// Names returns the service names.
func (r *Registry) Names() []string {
	names := make([]string, len(r.services))
	for i, s := range r.services {
		names[i] = s.Name
	}
	return names
}

// HasWrite tells whether any service exposes write actions.
func (r *Registry) HasWrite() bool {
	for _, s := range r.services {
		if len(s.Available(Write)) > 0 {
			return true
		}
	}
	return false
}

// Service looks up a service, with a helpful error when it does not exist.
func (r *Registry) Service(name string) (*Service, error) {
	for _, s := range r.services {
		if s.Name == name {
			return s, nil
		}
	}
	msg := fmt.Sprintf("unknown service %q.", name)
	if s := Suggest(name, r.Names()); s != "" {
		msg = fmt.Sprintf("unknown service %q, did you mean %q?", name, s)
	}
	return nil, fmt.Errorf("%s configured services: %s", msg, strings.Join(r.Names(), ", "))
}

// CallError is an error from Dispatch that the agent can act on. Usage, when
// set, is the usage of the action that was called.
type CallError struct {
	Err   error
	Usage string
	Hint  string
}

func (e *CallError) Error() string {
	var b strings.Builder
	b.WriteString("error: ")
	b.WriteString(e.Err.Error())
	if e.Usage != "" {
		b.WriteString("\nusage: ")
		b.WriteString(e.Usage)
	}
	if e.Hint != "" {
		b.WriteString("\nhint: ")
		b.WriteString(e.Hint)
	}
	return b.String()
}

func (e *CallError) Unwrap() error { return e.Err }

// Dispatch validates and runs an action through the tool of the given kind.
func (r *Registry) Dispatch(ctx context.Context, kind Kind, service, action string, args json.RawMessage) (any, error) {
	svc, err := r.Service(service)
	if err != nil {
		return nil, &CallError{Err: err}
	}
	helpHint := fmt.Sprintf("call help with service %q to list its actions", svc.Name)

	a, ok := svc.Action(action)
	if !ok {
		var names []string
		for _, a := range svc.Available(kind) {
			names = append(names, a.Name)
		}
		msg := fmt.Sprintf("unknown action %q for %s.", action, svc.Name)
		if s := Suggest(action, names); s != "" {
			msg = fmt.Sprintf("unknown action %q for %s, did you mean %q?", action, svc.Name, s)
		}
		if len(names) > 0 {
			msg += fmt.Sprintf(" %s actions: %s", kind.Tool(), strings.Join(names, ", "))
		}
		return nil, &CallError{Err: errors.New(msg), Hint: helpHint}
	}

	if a.Kind != kind {
		if a.Kind == Write && svc.ReadOnly {
			return nil, &CallError{Err: fmt.Errorf("%s %q changes data, but %s is read-only", svc.Name, a.Name, svc.Name)}
		}
		return nil, &CallError{
			Err:   fmt.Errorf("%s %q must be called with the %s tool, not %s", svc.Name, a.Name, a.Kind.Tool(), kind.Tool()),
			Usage: a.Usage(svc.Name),
		}
	}
	if a.Kind == Write && svc.ReadOnly {
		return nil, &CallError{Err: fmt.Errorf("%s is read-only", svc.Name)}
	}

	out, err := a.Call(ctx, args)
	if err != nil {
		var argsErr *ArgsError
		if errors.As(err, &argsErr) {
			return nil, &CallError{Err: fmt.Errorf("%s %s: %w", svc.Name, a.Name, err), Usage: a.Usage(svc.Name)}
		}
		return nil, &CallError{Err: fmt.Errorf("%s %s: %w", svc.Name, a.Name, err)}
	}
	return out, nil
}
