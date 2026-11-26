package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JulienVdG/AI-Cabin/internal/cabin"
	"github.com/JulienVdG/AI-Cabin/internal/fragments"

	"github.com/stretchr/testify/require"
)

// TestResolveFragments covers cabin resolution (active bundles, target dir,
// reference tree) and the not-a-cabin errors.
func TestResolveFragments(t *testing.T) {
	home := t.TempDir()
	cabinPath := filepath.Join(home, "cabin")
	header := `ai-cabin:
  cabin: test
  agents: [pi]
  features:
    - go
    - port-forward: {port: 5432, host: postgres}
    - port-forward
`
	require.NoError(t, os.MkdirAll(cabinPath, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(cabinPath, cabin.TaskfileName), []byte(header), 0o644))

	t.Run("Cabin", func(t *testing.T) {
		bundles, target, ref, err := resolveFragments(cabinPath)
		require.NoError(t, err)
		want := []string{"base", "agent-pi", "go", "port-forward", "port-forward"}
		require.Len(t, bundles, 5)
		for i, w := range want {
			require.Equal(t, w, bundles[i].Name, i)
		}
		require.Equal(t, 5432, bundles[3].Attrs["port"])
		require.Equal(t, filepath.Join(cabinPath, fragmentsSubdir), target)
		require.NotNil(t, ref)
	})

	t.Run("CurrentDir", func(t *testing.T) {
		oldwd, err := os.Getwd()
		require.NoError(t, err)
		defer os.Chdir(oldwd)
		t.Chdir(cabinPath)
		bundles, target, _, err := resolveFragments(".")
		require.NoError(t, err)
		require.Len(t, bundles, 5)
		require.Equal(t, filepath.Join(cabinPath, fragmentsSubdir), target)
	})

	t.Run("EmptyTaskfile", func(t *testing.T) {
		noHeader := filepath.Join(home, "no-header")
		require.NoError(t, os.MkdirAll(noHeader, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(noHeader, cabin.TaskfileName), []byte(""), 0o644))
		_, _, _, err := resolveFragments(noHeader)
		require.Error(t, err)
		require.ErrorIs(t, err, cabin.ErrNoHeader)
	})

	t.Run("MissingPath", func(t *testing.T) {
		_, _, _, err := resolveFragments(filepath.Join(home, "nope"))
		require.Error(t, err)
		require.ErrorIs(t, err, os.ErrNotExist)
	})

	t.Run("NotADir", func(t *testing.T) {
		filePath := filepath.Join(home, "just-a-file")
		require.NoError(t, os.WriteFile(filePath, []byte("x"), 0o644))
		_, _, _, err := resolveFragments(filePath)
		require.Error(t, err)
	})
}

// TestFragmentsList covers the bundle listing: every bundle of the fragment
// fallback chain (layers and embedded), in alphabetical order, with its
// enabled marker (header agents:/features:) and blueprint help, the marker
// for bundles without a blueprint facet, and the not-a-cabin error.
func TestFragmentsList(t *testing.T) {
	home := t.TempDir()
	cabinPath := filepath.Join(home, "cabin")
	header := `ai-cabin:
  cabin: test
  agents: [pi]
  features:
    - go
    - port-forward
    - port-forward: {port: 5432, host: postgres}
`
	require.NoError(t, os.MkdirAll(cabinPath, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(cabinPath, cabin.TaskfileName), []byte(header), 0o644))

	bundles, _, merged, _, err := resolveCabinFragments(cabinPath)
	require.NoError(t, err)
	require.Len(t, bundles, 5)
	require.Equal(t, "base", bundles[0].Name)
	require.Equal(t, "agent-pi", bundles[1].Name)
	require.Equal(t, "go", bundles[2].Name)

	t.Run("List", func(t *testing.T) {
		active := make(map[string]bool)
		for _, b := range bundles {
			active[b.Name] = true
		}
		names, cerr := fragments.CatalogNames(merged)
		require.NoError(t, cerr)
		// The test env renders with empty attrs (static help in every
		// embedded bundle, so the nil-attr render path is the one exercised).
		help := make(map[string]string)
		for _, name := range names {
			txt, herr := fragments.ReadHelp(merged, name, nil)
			require.NoError(t, herr)
			help[name] = txt
		}
		var sb strings.Builder
		listBundles(&sb, names, active, help)
		got := sb.String()
		lines := make(map[string]struct{})
		for _, l := range strings.Split(got, "\n") {
			lines[l] = struct{}{}
		}
		// Active bundles carry the (enabled) marker, inactive ones are
		// unmarked.
		for _, w := range []string{
			"agent-pi (enabled)",
			"base (enabled)",
			"go (enabled)",
			"port-forward (enabled)",
		} {
			_, ok := lines[w]
			require.True(t, ok, "missing line: %q", w)
		}
		_, ok := lines["agent-opencode"]
		require.True(t, ok, "agent-opencode should be unmarked")
		_, ok = lines["git-agent"]
		require.True(t, ok, "git-agent should be unmarked")
		require.Contains(t, got, "Base is always active")
		require.Equal(t, 1, strings.Count(got, "  (no help available)"))
		positions := make(map[string]int)
		order := []string{"agent-opencode", "agent-pi", "base", "git-agent", "go", "port-forward"}
		for _, w := range order {
			positions[w] = -1
		}
		for i, l := range strings.Split(got, "\n") {
			for _, w := range order {
				if positions[w] >= 0 {
					continue
				}
				if l == w || strings.HasPrefix(l, w+" (enabled)") {
					positions[w] = i
				}
			}
		}
		for i, w := range order {
			require.Greater(t, positions[w], -1, w)
			if i > 0 {
				require.Greater(t, positions[w], positions[order[i-1]])
			}
		}
	})

	t.Run("NotACabin", func(t *testing.T) {
		noHeader := filepath.Join(home, "no-header")
		require.NoError(t, os.MkdirAll(noHeader, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(noHeader, cabin.TaskfileName), []byte(""), 0o644))
		_, _, _, _, err := resolveCabinFragments(noHeader)
		require.Error(t, err)
		require.ErrorIs(t, err, cabin.ErrNoHeader)
	})
}
