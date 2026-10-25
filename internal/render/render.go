// Package render renders text/template fragments for cabin feature bundles.
//
// Attributes are top-level in templates ({{.port}}); profile vars are namespaced ({{.Vars.X}}), "Vars" being reserved.
// Undefined keys render as the literal <no value> (missingkey=invalid) and the rendering ends with ErrUndefinedVar.
package render

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"strings"
	"text/template"
)

var (
	// ErrUndefinedVar is returned when the rendered output contains the "<no value>" marker.
	ErrUndefinedVar = errors.New("template references an undefined variable (look for \"<no value>\" in the rendered output, or guard with {{if .X}} / {{default \"y\" .X}})")

	// ErrReservedAttr is returned when an attribute is named "Vars", which would shadow the profile-vars namespace.
	ErrReservedAttr = errors.New("attribute name \"Vars\" is reserved (used to namespace profile vars as {{.Vars.X}} in templates)")
)

// noValueMarker is the string text/template emits for an undefined key under missingkey=invalid.
const noValueMarker = "<no value>"

var funcMap = template.FuncMap{
	// default returns def when v is nil or an empty string, like Ansible's default filter.
	// Works on both absent keys (received as nil under missingkey=invalid) and present-but-empty values.
	"default": func(def any, v any) any {
		if v == nil {
			return def
		}
		if s, ok := v.(string); ok && s == "" {
			return def
		}
		return v
	},
	// lower stringifies and lowercases v, so attr values compare case-insensitively and
	// a YAML boolean matches its string alias (true == "true").
	// An absent key stringifies as the empty string, keeping the comparison false instead of surfacing a marker.
	"lower": func(v any) string {
		if v == nil {
			return ""
		}
		return strings.ToLower(fmt.Sprintf("%v", v))
	},
}

// Template holds a parsed entry template plus the context runtime includes need at execution:
// the merged fs.FS, the shell bundle path, and the entry delims.
type Template struct {
	t      *template.Template
	fs     fs.FS
	shell  string
	delims Delims
}

// newTemplate builds a Template with the package funcMap, missingkey=invalid, and custom delims when set.
//
// withIncludes registers the include functions.
func newTemplate(name string, delims Delims, withIncludes bool) *Template {
	t := template.New(name).Funcs(funcMap).Option("missingkey=invalid")
	if delims.Left != "" && delims.Right != "" {
		t = t.Delims(delims.Left, delims.Right)
	}
	tmpl := &Template{t: t, delims: delims}
	if withIncludes {
		t.Funcs(map[string]any{
			"include":        tmpl.Include,
			"includeDir":     tmpl.IncludeDir,
			"includePattern": tmpl.IncludePattern,
		})
	}
	return tmpl
}

// Delims selects the action delimiters a template is parsed with: the zero value keeps the default ("{{" / "}}").
// A skeleton whose content legitimately contains "{{" (e.g. a Taskfile runtime var) declares custom delims
// so scaffold-time substitutions do not collide with the embedded template syntax.
type Delims struct {
	Left  string
	Right string
}

// Parse reads the template at name from src and returns a parsed Template, ready to Execute.
func Parse(src fs.FS, name string, delims Delims) (*Template, error) {
	content, err := fs.ReadFile(src, name)
	if err != nil {
		return nil, fmt.Errorf("read template %q: %w", name, err)
	}
	tmpl := newTemplate(name, delims, true)
	tmpl.fs = src
	tmpl.shell = name
	// Parse the content as the body of the template named name, not via template.ParseFS:
	// it names the parsed body by the file's base name, a mismatch that leaves the
	// template unexecutable when name contains a directory component.
	if _, err := tmpl.t.Parse(string(content)); err != nil {
		return nil, fmt.Errorf("parse template %q: %w", name, err)
	}
	return tmpl, nil
}

// Execute renders the template into dst with the given profile vars and feature attrs:
// attrs are top-level ({{.port}}), vars are namespaced.
//
// The output is written even when ErrUndefinedVar is returned, so the broken file can be inspected.
func (t *Template) Execute(vars map[string]string, attrs map[string]any, dst io.Writer) error {
	if _, ok := attrs["Vars"]; ok {
		return ErrReservedAttr
	}

	data := make(map[string]any, len(attrs)+1)
	maps.Copy(data, attrs)
	data["Vars"] = vars

	scanner := newNoValueScanner(dst)
	if err := t.t.Execute(scanner, data); err != nil {
		return err
	}
	if scanner.found {
		return ErrUndefinedVar
	}
	return nil
}

// noValueScanner is an io.Writer that forwards writes to dst while scanning for the <no value> marker.
//
// It checks each write for the marker: text/template emits it atomically
// (a single Write of the constant), so no cross-Write buffer is needed.
type noValueScanner struct {
	dst   io.Writer
	found bool
}

func newNoValueScanner(dst io.Writer) *noValueScanner {
	return &noValueScanner{dst: dst}
}

func (s *noValueScanner) Write(p []byte) (int, error) {
	if !s.found && bytes.Contains(p, []byte(noValueMarker)) {
		s.found = true
	}
	return s.dst.Write(p)
}

// RenderString renders a template text to a string.
//
// It is used for filenames (a value, not a destination):
// on ErrUndefinedVar the partial string, with the "<no value>" marker, is returned alongside the error;
// callers must not use the result on error.
func RenderString(text string, vars map[string]string, attrs map[string]any, delims Delims) (string, error) {
	tmpl := newTemplate("string", delims, false)
	if _, err := tmpl.t.Parse(text); err != nil {
		return "", fmt.Errorf("parse template string: %w", err)
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(vars, attrs, &buf); err != nil {
		return buf.String(), err
	}
	return buf.String(), nil
}
