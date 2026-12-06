// Package guides embeds the Markdown guides shown by the help tool.
//
// Each guide lives in a directory named after its service, or in common/
// for guides that span several services. A guide starts with front matter:
//
//	---
//	summary: One line shown in the list of guides
//	requires: [radarr, seerr]
//	---
//
// requires is optional. A guide is listed only when all the services it
// requires are configured.
package guides

import (
	"embed"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"
)

//go:embed */*.md
var files embed.FS

// Common is the directory name of guides that span several services.
const Common = "common"

// Guide is one parsed guide.
type Guide struct {
	Name     string   // file name without extension
	Service  string   // directory: a service name, or Common
	Summary  string   // one-line description
	Requires []string // services that must be configured
	Body     string   // Markdown content without front matter
}

// Load parses all embedded guides.
func Load() ([]Guide, error) {
	return load(files)
}

func load(fsys fs.FS) ([]Guide, error) {
	paths, err := fs.Glob(fsys, "*/*.md")
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)
	var out []Guide
	for _, p := range paths {
		data, err := fs.ReadFile(fsys, p)
		if err != nil {
			return nil, err
		}
		g, err := parse(string(data))
		if err != nil {
			return nil, fmt.Errorf("guide %s: %w", p, err)
		}
		g.Service = path.Dir(p)
		g.Name = strings.TrimSuffix(path.Base(p), ".md")
		if g.Service != Common && len(g.Requires) == 0 {
			g.Requires = []string{g.Service}
		}
		out = append(out, g)
	}
	return out, nil
}

func parse(content string) (Guide, error) {
	var g Guide
	content = strings.ReplaceAll(content, "\r\n", "\n")
	rest, ok := strings.CutPrefix(content, "---\n")
	if !ok {
		return g, fmt.Errorf("missing front matter")
	}
	header, body, ok := strings.Cut(rest, "\n---\n")
	if !ok {
		return g, fmt.Errorf("unterminated front matter")
	}
	for _, line := range strings.Split(header, "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		switch strings.TrimSpace(key) {
		case "summary":
			g.Summary = value
		case "requires":
			value = strings.Trim(value, "[]")
			for _, s := range strings.Split(value, ",") {
				if s = strings.TrimSpace(s); s != "" {
					g.Requires = append(g.Requires, s)
				}
			}
		default:
			return g, fmt.Errorf("unknown front matter key %q", key)
		}
	}
	if g.Summary == "" {
		return g, fmt.Errorf("summary is required")
	}
	g.Body = strings.TrimSpace(body)
	return g, nil
}
