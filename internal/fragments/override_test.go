package fragments

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/JulienVdG/AI-Cabin/internal/cabin"
	"github.com/JulienVdG/AI-Cabin/internal/writestrategy"

	"github.com/stretchr/testify/require"
)

var testTree = map[string]string{
	"base/deps/install.sh":                 "#!/bin/sh\necho base\n",
	"base/setup/greywall.json.tmpl":        "{}\n",
	"agent-pi/deps/50-pi.sh":               "echo pi\n",
	"agent-pi/setup/models.json.tmpl":      "{}\n",
	"port-forward/deps/50-socat.sh.tmpl":   "socat {{.port}}\n",
	"port-forward/setup/forward.json.tmpl": "{}\n",
}

var testBundles = []cabin.FeatureRef{
	{Name: "base"},
	{Name: "agent-pi"},
	{Name: "port-forward"},
	{Name: "port-forward"}, // A second instance, deduplicated.
	{Name: "ghost"},        // Missing from the reference, skipped.
}

// refFS builds a read-only MapFS reference from testTree.
func refFS() fs.FS {
	m := fstest.MapFS{}
	for k, v := range testTree {
		m[k] = &fstest.MapFile{Data: []byte(v)}
	}
	return m
}

// containsS reports whether s is in slice.
func containsS(slice []string, s string) bool {
	for _, x := range slice {
		if x == s {
			return true
		}
	}
	return false
}

// requireNotExists reports that p is absent from the file system.
func requireNotExists(t *testing.T, p string) {
	if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected %q not to exist, got %v", p, err)
	}
}

// readFile reads p, failing the test on error.
func readFile(t *testing.T, p string) string {
	b, err := os.ReadFile(p)
	require.NoError(t, err)
	return string(b)
}

// TestMaterializeOverride covers skip-existing, force overwrite and user-edit
// preservation across re-runs.
func TestMaterializeOverride(t *testing.T) {
	tmp := t.TempDir()
	ref := refFS()
	target := filepath.Join(tmp, "fragments")

	written, skipped, err := MaterializeOverride(ref, testBundles, target, writestrategy.SkipCreator{})
	require.NoError(t, err)
	require.Len(t, written, 6)
	require.Equal(t, 0, skipped)
	for _, f := range written {
		require.FileExists(t, filepath.Join(target, f))
	}

	// Re-run: everything skipped.
	written, skipped, err = MaterializeOverride(ref, testBundles, target, writestrategy.SkipCreator{})
	require.NoError(t, err)
	require.Len(t, written, 0)
	require.Equal(t, 6, skipped)

	// Skip keeps user edits; force restores the reference.
	pi := filepath.Join(target, "agent-pi/deps/50-pi.sh")
	require.NoError(t, os.WriteFile(pi, []byte("echo edited\n"), 0o644))
	written, skipped, err = MaterializeOverride(ref, testBundles, target, writestrategy.SkipCreator{})
	require.NoError(t, err)
	require.Len(t, written, 0)
	require.Equal(t, 6, skipped)
	require.Contains(t, readFile(t, pi), "edited")

	written, skipped, err = MaterializeOverride(ref, testBundles, target, writestrategy.TruncateCreator{})
	require.NoError(t, err)
	require.Len(t, written, 6)
	require.Equal(t, 0, skipped)
	content := readFile(t, pi)
	require.Contains(t, content, "pi")
	require.NotContains(t, content, "edited")
}

// TestMaterializeOverride_Error returns an error when the target is not a
// directory.
func TestMaterializeOverride_Error(t *testing.T) {
	tmp := t.TempDir()
	bad := filepath.Join(tmp, "fragments")
	require.NoError(t, os.WriteFile(bad, []byte("x"), 0o644))
	_, _, err := MaterializeOverride(refFS(), testBundles, bad, writestrategy.SkipCreator{})
	require.Error(t, err)
}

// TestDiff covers the no-layer, identical, differing, override-only and
// embedded-only classifications, and the unified diff text.
func TestDiff(t *testing.T) {
	tmp := t.TempDir()
	ref := refFS()
	target := filepath.Join(tmp, "fragments")

	// No override layer: everything embedded-only, no diff.
	r, err := Diff(ref, testBundles, target, true)
	require.NoError(t, err)
	require.False(t, r.HasDiffs())
	require.Len(t, r.EmbeddedOnly, 6)

	// Identical layer.
	_, _, err = MaterializeOverride(ref, testBundles, target, writestrategy.TruncateCreator{})
	require.NoError(t, err)
	r, err = Diff(ref, testBundles, target, true)
	require.NoError(t, err)
	require.False(t, r.HasDiffs())
	require.Len(t, r.Identical, 6)

	// One differing file: unified diff.
	pi := filepath.Join(target, "agent-pi/deps/50-pi.sh")
	require.NoError(t, os.WriteFile(pi, []byte("echo pi\nextra\n"), 0o644))
	r, err = Diff(ref, testBundles, target, true)
	require.NoError(t, err)
	require.True(t, r.HasDiffs())
	require.Len(t, r.Differs, 1)
	require.Equal(t, "agent-pi/deps/50-pi.sh", r.Differs[0].Rel)
	require.Contains(t, r.Differs[0].Diff, "+extra")

	// Local file (non-bundle prefix): override-only.
	require.NoError(t, os.MkdirAll(filepath.Join(target, "custom"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(target, "custom", "sh"), []byte("x\n"), 0o644))
	r, err = Diff(ref, testBundles, target, true)
	require.NoError(t, err)
	require.Len(t, r.OverrideOnly, 1)
	require.Equal(t, "custom/sh", r.OverrideOnly[0])

	// Delete the differing file: it becomes embedded-only.
	require.NoError(t, os.Remove(pi))
	r, err = Diff(ref, testBundles, target, true)
	require.NoError(t, err)
	require.True(t, r.HasDiffs())
	require.Contains(t, r.OverrideOnly, "custom/sh")
}

// TestPrune covers the full prune (layer removed), dry-run, and the partial
// prune where differing and override-only files survive with their dirs.
func TestPrune(t *testing.T) {
	tmp := t.TempDir()
	ref := refFS()
	target := filepath.Join(tmp, "fragments")

	// Full prune: everything identical -> all files and dirs removed,
	// including the layer itself.
	_, _, err := MaterializeOverride(ref, testBundles, target, writestrategy.TruncateCreator{})
	require.NoError(t, err)
	res, err := Prune(ref, testBundles, target, false)
	require.NoError(t, err)
	require.Len(t, res.Files, 6)
	require.True(t, containsS(res.Dirs, ""))
	requireNotExists(t, target)

	// Dry-run reports but removes nothing.
	_, _, err = MaterializeOverride(ref, testBundles, target, writestrategy.TruncateCreator{})
	require.NoError(t, err)
	res, err = Prune(ref, testBundles, target, true)
	require.NoError(t, err)
	require.Len(t, res.Files, 6)
	require.DirExists(t, target)

	// Partial: differing + override-only files survive, their dirs too.
	pi := filepath.Join(target, "agent-pi/deps/50-pi.sh")
	require.NoError(t, os.WriteFile(pi, []byte("echo edited\n"), 0o644))
	require.NoError(t, os.MkdirAll(filepath.Join(target, "custom"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(target, "custom", "sh"), []byte("x\n"), 0o644))
	res, err = Prune(ref, testBundles, target, false)
	require.NoError(t, err)
	require.Len(t, res.Files, 5)
	require.True(t, containsS(res.Files, "base/deps/install.sh"))
	require.False(t, containsS(res.Files, "agent-pi/deps/50-pi.sh"))
	require.FileExists(t, pi)
	require.DirExists(t, target)
	requireNotExists(t, filepath.Join(target, "base"))
}
