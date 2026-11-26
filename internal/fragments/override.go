package fragments

// fragments manages the cabin fragment override layer (<cabin>/fragments).

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/pmezard/go-difflib/difflib"

	"github.com/JulienVdG/AI-Cabin/internal/cabin"
	"github.com/JulienVdG/AI-Cabin/internal/unionfs"
	"github.com/JulienVdG/AI-Cabin/internal/writestrategy"
)

// walkable returns ref as a walkFS so fs.WalkDir can traverse it.
//
// The reference is assumed read-only for the duration of the operation.
func walkable(ref fs.FS) (walkFS, error) {
	wfs, ok := unionfs.New(ref).(walkFS)
	if !ok {
		return nil, errors.New("walkable: unionfs wrapper failed to provide ReadDirFS/StatFS")
	}
	return wfs, nil
}

// uniqueBundles returns the unique bundle names from refs, preserving order.
//
// Duplicates are safe to drop: repeated bundles ship identical fragments.
func uniqueBundles(refs []cabin.FeatureRef) []string {
	seen := make(map[string]bool)
	var out []string
	for _, r := range refs {
		if seen[r.Name] {
			continue
		}
		seen[r.Name] = true
		out = append(out, r.Name)
	}
	return out
}

// filesUnder lists the forward-slash relpaths of the files under the given bundle roots of wfs, relative to the fs root.
//
// A missing bundle root is skipped.
func filesUnder(wfs walkFS, bundles []string) ([]string, error) {
	var out []string
	for _, b := range bundles {
		err := fs.WalkDir(wfs, b, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			out = append(out, p)
			return nil
		})
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("walk bundle %q: %w", b, err)
		}
	}
	sort.Strings(out)
	return out, nil
}

// classification holds the byte content of both sides and the per-file partition of the comparison.
type classification struct {
	ref       map[string][]byte // ref is the reference side, scoped to the active bundles.
	tgt       map[string][]byte // tgt is the override side, the whole layer (local content may live under a non-bundle prefix).
	identical []string
	differ    []string
	refOnly   []string
	tgtOnly   []string
}

// targetFiles lists every file under targetDir as relpath -> bytes.
//
// The override layer is not bundle-scoped; an absent targetDir is an empty layer (nothing local), not an error.
func targetFiles(targetDir string) (map[string][]byte, error) {
	info, err := os.Stat(targetDir)
	switch {
	case err != nil:
		if errors.Is(err, os.ErrNotExist) {
			return make(map[string][]byte), nil
		}
		return nil, fmt.Errorf("stat %q: %w", targetDir, err)
	case !info.IsDir():
		return nil, fmt.Errorf("%q is not a directory", targetDir)
	}
	files := make(map[string][]byte)
	dir := os.DirFS(targetDir)
	err = fs.WalkDir(dir, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		b, err := fs.ReadFile(dir, p)
		if err != nil {
			return fmt.Errorf("read %q: %w", p, err)
		}
		files[p] = b
		return nil
	})
	return files, err
}

// classify populates c with both sides' content and the per-file partition.
//
// The reference side is scoped to the active bundles; the override side covers the whole layer.
func classify(ref fs.FS, bundles []cabin.FeatureRef, targetDir string, c *classification) error {
	w, err := walkable(ref)
	if err != nil {
		return err
	}
	files, err := filesUnder(w, uniqueBundles(bundles))
	if err != nil {
		return err
	}
	c.ref = make(map[string][]byte)
	for _, rel := range files {
		b, err := fs.ReadFile(w, rel)
		if err != nil {
			return fmt.Errorf("read reference %q: %w", rel, err)
		}
		c.ref[rel] = b
	}
	c.tgt, err = targetFiles(targetDir)
	if err != nil {
		return err
	}

	seen := make(map[string]bool)
	for rel := range c.ref {
		seen[rel] = true
	}
	for rel := range c.tgt {
		seen[rel] = true
	}
	for rel := range seen {
		r, inRef := c.ref[rel]
		t, inTgt := c.tgt[rel]
		switch {
		case inRef && inTgt:
			if bytes.Equal(r, t) {
				c.identical = append(c.identical, rel)
			} else {
				c.differ = append(c.differ, rel)
			}
		case inRef:
			c.refOnly = append(c.refOnly, rel)
		default:
			c.tgtOnly = append(c.tgtOnly, rel)
		}
	}
	sort.Strings(c.identical)
	sort.Strings(c.differ)
	sort.Strings(c.refOnly)
	sort.Strings(c.tgtOnly)
	return nil
}

// MaterializeOverride copies the active bundles' files into the override layer (targetDir), mirroring the reference layout.
//
// opener selects skip-existing (writestrategy.SkipCreator) or overwrite (writestrategy.TruncateCreator).
// Returns the written relpaths, the skipped count and the aggregated error; a skip is never an error.
func MaterializeOverride(ref fs.FS, bundles []cabin.FeatureRef, targetDir string, opener writestrategy.FileCreator) ([]string, int, error) {
	w, err := walkable(ref)
	if err != nil {
		return nil, 0, err
	}
	files, err := filesUnder(w, uniqueBundles(bundles))
	if err != nil {
		return nil, 0, err
	}
	var written []string
	skipped := 0
	var errs []error
	for _, rel := range files {
		dstPath := filepath.Join(targetDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dstPath), writestrategy.DirPerm); err != nil {
			errs = append(errs, fmt.Errorf("mkdir %q: %w", filepath.Dir(dstPath), err))
			continue
		}
		dst, err := opener.Create(dstPath)
		switch {
		case errors.Is(err, writestrategy.ErrSkip):
			skipped++
			_ = dst.Close()
			continue
		case err != nil:
			errs = append(errs, fmt.Errorf("create %q: %w", dstPath, err))
			continue
		}
		src, err := w.Open(rel)
		if err != nil {
			errs = append(errs, fmt.Errorf("open reference %q: %w", rel, err))
			_ = dst.Close()
			continue
		}
		_, cerr := io.Copy(dst, src)
		_ = src.Close()
		if cerr != nil {
			errs = append(errs, fmt.Errorf("copy %q -> %q: %w", rel, dstPath, cerr))
			_ = dst.Close()
			continue
		}
		if cerr := dst.Close(); cerr != nil {
			errs = append(errs, fmt.Errorf("close %q: %w", dstPath, cerr))
			continue
		}
		written = append(written, rel)
	}
	if len(errs) > 0 {
		return written, skipped, errors.Join(errs...)
	}
	return written, skipped, nil
}

// DiffReport classifies the override layer against the reference.
//
// Differs carries a unified diff from the reference to the override.
// Identical is populated only when includeIdentical is true.
type DiffReport struct {
	Differs      []FileDiff
	EmbeddedOnly []string
	OverrideOnly []string
	Identical    []string
}

// FileDiff is one differing file.
//
// Rel is the file relpath; Diff is the unified diff from reference to override.
type FileDiff struct {
	Rel  string
	Diff string
}

// Diff compares targetDir (the override layer itself, i.e. <cabin>/fragments) against ref for the active bundles.
//
// includeIdentical populates Identical.
func Diff(ref fs.FS, bundles []cabin.FeatureRef, targetDir string, includeIdentical bool) (*DiffReport, error) {
	var c classification
	if err := classify(ref, bundles, targetDir, &c); err != nil {
		return nil, err
	}
	diffs := make([]FileDiff, 0, len(c.differ))
	for _, rel := range c.differ {
		d, err := unifiedDiff(c.ref[rel], c.tgt[rel], rel)
		if err != nil {
			return nil, err
		}
		diffs = append(diffs, FileDiff{Rel: rel, Diff: d})
	}
	r := &DiffReport{
		Differs:      diffs,
		EmbeddedOnly: c.refOnly,
		OverrideOnly: c.tgtOnly,
	}
	if includeIdentical {
		r.Identical = c.identical
	}
	return r, nil
}

// HasDiffs reports whether the override layer diverges from the reference.
//
// A diverging local file differs from the reference or is one the reference does not know about.
// Reference-only files do not count.
func (r *DiffReport) HasDiffs() bool {
	return len(r.Differs) > 0 || len(r.OverrideOnly) > 0
}

// PruneResult is what Prune removed from the override layer.
//
// It holds the deleted files (byte-identical to the reference) and the dirs that became empty
// (deepest first, relpaths with "" for the layer itself).
type PruneResult struct {
	Files []string
	Dirs  []string
}

// Prune removes byte-identical files and empty dirs from targetDir, returning what was removed.
//
// The reference is scoped to the active bundles.
// Local content is never touched: a differing file or one the reference does not know about.
// dryRun reports without writing.
func Prune(ref fs.FS, bundles []cabin.FeatureRef, targetDir string, dryRun bool) (*PruneResult, error) {
	var c classification
	if err := classify(ref, bundles, targetDir, &c); err != nil {
		return nil, err
	}
	res := &PruneResult{Files: append([]string{}, c.identical...)}
	if len(res.Files) == 0 {
		return res, nil // nothing identical: nothing to prune
	}
	removed := make(map[string]bool)
	var errs []error
	for _, rel := range res.Files {
		removed[rel] = true
		if !dryRun {
			p := filepath.Join(targetDir, filepath.FromSlash(rel))
			if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
				errs = append(errs, fmt.Errorf("remove %q: %w", p, err))
			}
		}
	}
	dirs, tree, err := layerTree(targetDir)
	if err != nil {
		return nil, fmt.Errorf("walk %q: %w", targetDir, err)
	}
	for _, d := range dirs {
		allGone := true
		for _, e := range tree[d] {
			if !removed[path.Join(d, e)] {
				allGone = false
				break
			}
		}
		if allGone {
			removed[d] = true
			abs := targetDir
			if d != "" {
				abs = filepath.Join(targetDir, filepath.FromSlash(d))
			}
			if dryRun {
				res.Dirs = append(res.Dirs, d)
				continue
			}
			if err := os.Remove(abs); err != nil && !errors.Is(err, os.ErrNotExist) {
				errs = append(errs, fmt.Errorf("remove dir %q: %w", abs, err))
				continue
			}
			res.Dirs = append(res.Dirs, d)
		}
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return res, nil
}

// layerTree walks the override layer.
//
// It returns dirs, every dir relpath ("": the layer itself), sorted deepest first, and tree,
// mapping each dir relpath to the names of its immediate children, files and subdirectories.
// targetDir must be a directory.
func layerTree(targetDir string) (dirs []string, tree map[string][]string, err error) {
	dirs = make([]string, 0)
	tree = make(map[string][]string)
	err = fs.WalkDir(os.DirFS(targetDir), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel := p
		if rel == "." {
			rel = ""
		}
		switch {
		case d.IsDir():
			dirs = append(dirs, rel)
		default:
			parent := ""
			if i := strings.LastIndexByte(p, '/'); i >= 0 {
				parent = p[:i]
			}
			tree[parent] = append(tree[parent], path.Base(p))
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	// Add subdir children so the allGone check accounts for subdirs not marked
	// for removal.
	for _, d := range dirs {
		if d == "" {
			continue
		}
		parent := ""
		if i := strings.LastIndexByte(d, '/'); i >= 0 {
			parent = d[:i]
		}
		tree[parent] = append(tree[parent], path.Base(d))
	}
	sort.Slice(dirs, func(i, j int) bool {
		return len(dirs[i]) > len(dirs[j])
	})
	return dirs, tree, nil
}

// unifiedDiff builds the unified diff of a (upstream) into b (override).
//
// name is used for the file header.
func unifiedDiff(a, b []byte, name string) (string, error) {
	d := difflib.UnifiedDiff{
		A:        difflib.SplitLines(strings.TrimSuffix(string(a), "\n")),
		FromFile: name,
		B:        difflib.SplitLines(strings.TrimSuffix(string(b), "\n")),
		ToFile:   name,
	}
	return difflib.GetUnifiedDiffString(d)
}
