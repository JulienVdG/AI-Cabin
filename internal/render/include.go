// include.go carries the include functions bound into each entry's FuncMap.

package render

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// IncludeItem is one file assembled by includeDir or includePattern: Key is the named "key" group, then numeric group 1,
// then the stem (basename minus ".tmpl"); File is the full path resolved against the shell file;
// Value is the trimmed rendered content (a Stringer); Groups holds the pattern's declared groups (named + numeric) or is nil.
type IncludeItem struct {
	Key    string
	File   string
	Value  *bytes.Buffer
	Groups map[string]string
}

// renderFile parses p from t.fs and renders it with the entry delims and dot, returning the trimmed output as a Stringer.
func (t *Template) renderFile(p string, dot any) (*bytes.Buffer, error) {
	sub, err := Parse(t.fs, p, t.delims)
	if err != nil {
		return nil, fmt.Errorf("parse: %w", err)
	}
	buf := &bytes.Buffer{}
	if err := sub.t.Execute(buf, dot); err != nil {
		return nil, fmt.Errorf("render: %w", err)
	}
	return bytes.NewBuffer(bytes.TrimSpace(buf.Bytes())), nil
}

// Include renders the file at p, relative to the shell directory, with the entry delims and the current context dot,
// returning the trimmed rendered content as a Stringer.
//
// A missing file, or including the shell itself, is an error.
func (t *Template) Include(p string, dot any) (*bytes.Buffer, error) {
	resolved := path.Join(path.Dir(t.shell), p)
	if resolved == t.shell {
		return nil, fmt.Errorf("include %q matches the shell itself", p)
	}
	return t.renderFile(resolved, dot)
}

// IncludeDir renders every ".tmpl" file directly under dir (relative to the shell file, non-recursive) and returns
// one item per file, sorted by basename. A file error is collected, not fatal; the remaining files still render.
func (t *Template) IncludeDir(dir string, dot any) ([]IncludeItem, error) {
	dirPath := path.Join(path.Dir(t.shell), dir)
	entries, err := fs.ReadDir(t.fs, dirPath)
	if err != nil {
		return nil, fmt.Errorf("includeDir %q: %w", dir, err)
	}
	var items []IncludeItem
	var errs []error
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".tmpl") {
			continue
		}
		full := path.Join(dirPath, e.Name())
		if full == t.shell {
			return nil, fmt.Errorf("includeDir %q matches the shell itself", dir)
		}
		buf, rerr := t.renderFile(full, dot)
		if rerr != nil {
			errs = append(errs, fmt.Errorf("include %s: %w", full, rerr))
			continue
		}
		stem := strings.TrimSuffix(e.Name(), ".tmpl")
		items = append(items, IncludeItem{Key: stem, File: full, Value: buf})
	}
	if len(errs) > 0 {
		return items, errors.Join(errs...)
	}
	return items, nil
}

// IncludePattern renders every ".tmpl" file under a scope matching pat and returns one item per match,
// sorted by basename. pat is split at its last "/":
// - the prefix is a scope directory relative to the shell file (absent or "." = the shell directory),
// - the suffix is a regex anchored on the basename (full match).
// Errors are collected, not fatal; a scope with no match yields an empty slice.
func (t *Template) IncludePattern(pat string, dot any) ([]IncludeItem, error) {
	idx := strings.LastIndex(pat, "/")
	scope, namePat := ".", pat
	if idx >= 0 {
		scope, namePat = pat[:idx], pat[idx+1:]
	}
	if scope == "" {
		scope = "."
	}
	if namePat == "" {
		return nil, fmt.Errorf("includePattern %q: pattern has no name part", pat)
	}
	re, err := regexp.Compile(namePat)
	if err != nil {
		return nil, fmt.Errorf("includePattern %q: %w", pat, err)
	}
	scopeDir := path.Join(path.Dir(t.shell), scope)
	info, err := fs.Stat(t.fs, scopeDir)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("includePattern %q: scope %q: %w", pat, scope, err)
	}
	entries, err := fs.ReadDir(t.fs, scopeDir)
	if err != nil {
		return nil, fmt.Errorf("includePattern %q: %w", pat, err)
	}
	var items []IncludeItem
	var errs []error
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".tmpl") {
			continue
		}
		full := path.Join(scopeDir, e.Name())
		m := re.FindStringSubmatch(e.Name())
		if m == nil || m[0] != e.Name() {
			continue
		}
		if full == t.shell {
			return nil, fmt.Errorf("includePattern %q matches the shell itself", pat)
		}
		groups := make(map[string]string)
		for _, name := range re.SubexpNames() {
			i := re.SubexpIndex(name)
			if i >= 0 {
				groups[name] = m[i]
			}
		}
		for j := 1; j < len(m); j++ {
			groups[strconv.Itoa(j)] = m[j]
		}
		stem := strings.TrimSuffix(e.Name(), ".tmpl")
		key := groups["key"]
		if key == "" {
			key = groups["1"]
		}
		if key == "" {
			key = stem
		}
		buf, rerr := t.renderFile(full, dot)
		if rerr != nil {
			errs = append(errs, fmt.Errorf("include %s: %w", full, rerr))
			continue
		}
		items = append(items, IncludeItem{Key: key, File: full, Value: buf, Groups: groups})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].File < items[j].File })
	if len(errs) > 0 {
		return items, errors.Join(errs...)
	}
	return items, nil
}
