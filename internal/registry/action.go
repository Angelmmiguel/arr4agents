// Package registry defines the actions exposed through the query and do
// tools. Each action is declared once, with a typed args struct, and the
// registry derives its documentation and validation from it.
package registry

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"sort"
	"strings"
)

// Kind tells whether an action only reads data or changes it.
type Kind int

const (
	// Read actions are exposed through the query tool.
	Read Kind = iota
	// Write actions are exposed through the do tool.
	Write
)

// Tool returns the name of the MCP tool that runs actions of this kind.
func (k Kind) Tool() string {
	if k == Write {
		return "do"
	}
	return "query"
}

// Action is a single operation on a service.
type Action struct {
	Name    string
	Summary string
	Kind    Kind
	params  []param
	argType reflect.Type
	run     func(ctx context.Context, args reflect.Value) (any, error)
}

type param struct {
	name     string
	typ      string // type shown to the agent
	help     string
	def      string // default value, as JSON
	required bool
	enum     []string
	index    int
}

// ArgsError is returned when the args of a call are invalid. It is shown to
// the agent together with the usage of the action.
type ArgsError struct {
	Msg string
}

func (e *ArgsError) Error() string { return e.Msg }

// NewAction declares an action. A is a struct whose exported fields are the args
// of the action, described with tags:
//
//	json:"name"        arg name (required)
//	required:"true"    the arg must be present
//	default:"value"    value used when the arg is absent
//	enum:"a,b,c"       allowed values (string and []string args)
//	help:"text"        description shown to the agent
//
// Supported field types are string, int, bool, float64, []string and []int.
// NewAction panics on an invalid declaration, which is a programming error.
func NewAction[A any](name, summary string, kind Kind, run func(ctx context.Context, args A) (any, error)) Action {
	t := reflect.TypeFor[A]()
	if t.Kind() != reflect.Struct {
		panic(fmt.Sprintf("action %s: args must be a struct, got %s", name, t))
	}
	a := Action{
		Name:    name,
		Summary: summary,
		Kind:    kind,
		argType: t,
		run: func(ctx context.Context, v reflect.Value) (any, error) {
			return run(ctx, v.Interface().(A))
		},
	}
	for i := range t.NumField() {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		p := param{
			name:     strings.Split(f.Tag.Get("json"), ",")[0],
			help:     f.Tag.Get("help"),
			required: f.Tag.Get("required") == "true",
			index:    i,
		}
		if p.name == "" || p.name == "-" {
			panic(fmt.Sprintf("action %s: field %s needs a json tag", name, f.Name))
		}
		p.typ = typeName(f.Type)
		if p.typ == "" {
			panic(fmt.Sprintf("action %s: unsupported type %s for %s", name, f.Type, p.name))
		}
		if e := f.Tag.Get("enum"); e != "" {
			p.enum = strings.Split(e, ",")
		}
		if d, ok := f.Tag.Lookup("default"); ok {
			if f.Type.Kind() == reflect.String {
				b, _ := json.Marshal(d)
				d = string(b)
			}
			// Check the default decodes into the field.
			if err := json.Unmarshal([]byte(d), reflect.New(f.Type).Interface()); err != nil {
				panic(fmt.Sprintf("action %s: invalid default for %s: %v", name, p.name, err))
			}
			p.def = d
		}
		a.params = append(a.params, p)
	}
	return a
}

func typeName(t reflect.Type) string {
	switch t.Kind() {
	case reflect.String:
		return "string"
	case reflect.Int, reflect.Int64:
		return "int"
	case reflect.Bool:
		return "bool"
	case reflect.Float64:
		return "number"
	case reflect.Slice:
		if elem := typeName(t.Elem()); elem == "string" || elem == "int" {
			return elem + "[]"
		}
	}
	return ""
}

// Call validates the raw JSON args and runs the action.
func (a *Action) Call(ctx context.Context, raw json.RawMessage) (any, error) {
	v, err := a.decode(raw)
	if err != nil {
		return nil, err
	}
	return a.run(ctx, v)
}

func (a *Action) decode(raw json.RawMessage) (reflect.Value, error) {
	v := reflect.New(a.argType).Elem()

	fields := map[string]json.RawMessage{}
	if trimmed := bytes.TrimSpace(raw); len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
		if err := json.Unmarshal(trimmed, &fields); err != nil {
			return v, &ArgsError{Msg: "args must be a JSON object"}
		}
	}

	var names []string
	for _, p := range a.params {
		names = append(names, p.name)
	}
	var unknown []string
	for k := range fields {
		if !slices.Contains(names, k) {
			unknown = append(unknown, k)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		msg := fmt.Sprintf("unknown arg %q", unknown[0])
		if s := Suggest(unknown[0], names); s != "" {
			msg += fmt.Sprintf(", did you mean %q?", s)
		}
		return v, &ArgsError{Msg: msg}
	}

	for _, p := range a.params {
		data, ok := fields[p.name]
		if ok && bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
			ok = false
		}
		if !ok {
			if p.required {
				return v, &ArgsError{Msg: fmt.Sprintf("missing required arg %q", p.name)}
			}
			if p.def == "" {
				continue
			}
			data = json.RawMessage(p.def)
		}
		field := v.Field(p.index)
		if err := json.Unmarshal(data, field.Addr().Interface()); err != nil {
			return v, &ArgsError{Msg: fmt.Sprintf("arg %q must be %s, got %s", p.name, p.typ, data)}
		}
		if err := p.checkEnum(field); err != nil {
			return v, err
		}
	}
	return v, nil
}

func (p *param) checkEnum(field reflect.Value) error {
	if len(p.enum) == 0 {
		return nil
	}
	var values []string
	switch field.Kind() {
	case reflect.String:
		values = []string{field.String()}
	case reflect.Slice:
		if s, ok := field.Interface().([]string); ok {
			values = s
		}
	}
	for _, val := range values {
		if !slices.Contains(p.enum, val) {
			return &ArgsError{Msg: fmt.Sprintf("arg %q must be one of %s, got %q", p.name, strings.Join(p.enum, "|"), val)}
		}
	}
	return nil
}

// Signature describes the args for the help output, one per line.
func (a *Action) Signature() []string {
	var lines []string
	for _, p := range a.params {
		var attrs []string
		if len(p.enum) > 0 {
			attrs = append(attrs, "one of "+strings.Join(p.enum, "|"))
		} else {
			attrs = append(attrs, p.typ)
		}
		switch {
		case p.required:
			attrs = append(attrs, "required")
		case p.def != "":
			attrs = append(attrs, "default "+p.def)
		}
		line := fmt.Sprintf("%s (%s)", p.name, strings.Join(attrs, ", "))
		if p.help != "" {
			line += ": " + p.help
		}
		lines = append(lines, line)
	}
	return lines
}

// Usage returns a compact call example, e.g.
// do radarr add {"tmdb_id": int, "search"?: bool}.
func (a *Action) Usage(service string) string {
	var args []string
	for _, p := range a.params {
		opt := "?"
		if p.required {
			opt = ""
		}
		typ := p.typ
		if len(p.enum) > 0 {
			typ = strings.Join(p.enum, "|")
		}
		args = append(args, fmt.Sprintf("%q%s: %s", p.name, opt, typ))
	}
	return fmt.Sprintf("%s %s %s {%s}", a.Kind.Tool(), service, a.Name, strings.Join(args, ", "))
}
