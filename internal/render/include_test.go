// include_test.go tests the includeDir and includePattern receiver methods on render.Template,
// at the method level and as template functions.

package render_test

import (
	"bytes"
	"encoding/json"
	"sort"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/JulienVdG/AI-Cabin/internal/render"
)

// newIncludeTmpl parses the shell at setup/t.tmpl from fsys.
func newIncludeTmpl(t *testing.T, fsys fstest.MapFS) *render.Template {
	tmpl, err := render.Parse(fsys, "setup/t.tmpl", render.Delims{})
	require.NoError(t, err)
	return tmpl
}

func orderedKeys(m map[string]any) []string {
	var keys []string
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func TestIncludeDir(t *testing.T) {
	fsys := fstest.MapFS{
		"setup/t.tmpl":                 {Data: []byte("x")},
		"setup/provider/a.json.tmpl":   {Data: []byte(`{"id":"{{.X}}"}`)},
		"setup/provider/b.json.tmpl":   {Data: []byte(`{"id":"{{.X}}"}`)},
		"setup/provider/c.json.tmpl":   {Data: []byte(`{"id":"{{.X}}"}`)},
		"setup/provider/other.txt":     {Data: []byte("ignored")},
		"setup/provider/sub/deep.tmpl": {Data: []byte("ignored")},
	}
	tmpl := newIncludeTmpl(t, fsys)

	t.Run("RenderedSharedDotSorted", func(t *testing.T) {
		items, err := tmpl.IncludeDir("provider/", map[string]any{"X": "outer"})
		require.NoError(t, err)
		require.Len(t, items, 3)
		require.Equal(t, "a.json", items[0].Key)
		require.Equal(t, "b.json", items[1].Key)
		require.Equal(t, "c.json", items[2].Key)
		require.Equal(t, "setup/provider/a.json.tmpl", items[0].File)
		assert.Nil(t, items[0].Groups)
		assert.Equal(t, `{"id":"outer"}`, items[0].Value.String())
	})

	t.Run("MissingDir", func(t *testing.T) {
		_, err := tmpl.IncludeDir("nope/", nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "nope/")
	})

	t.Run("SelfMatch", func(t *testing.T) {
		// The shell itself is a .tmpl in its own directory: including it
		// would cycle.
		_, err := tmpl.IncludeDir(".", nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "shell itself")
	})

	t.Run("MultiErrorsCollected", func(t *testing.T) {
		fsys["setup/provider/a.json.tmpl"] = &fstest.MapFile{Data: []byte("{{"), Mode: 0666}
		fsys["setup/provider/c.json.tmpl"] = &fstest.MapFile{Data: []byte("{{"), Mode: 0666}
		items, err := tmpl.IncludeDir("provider/", map[string]any{"X": "outer"})
		require.Error(t, err)
		require.Len(t, items, 1)
		assert.Equal(t, "b.json", items[0].Key)
		assert.Contains(t, err.Error(), "a.json.tmpl")
		assert.Contains(t, err.Error(), "c.json.tmpl")
	})
}

func TestIncludePattern(t *testing.T) {
	fsys := fstest.MapFS{
		"setup/t.tmpl":                   {Data: []byte("x")},
		"setup/provider/a.json.tmpl":     {Data: []byte(`{"id":"a"}`)},
		"setup/provider/b.json.tmpl":     {Data: []byte(`{"id":"b"}`)},
		"setup/provider/sub/c.json.tmpl": {Data: []byte(`{"id":"c"}`)},
	}
	tmpl := newIncludeTmpl(t, fsys)

	t.Run("NamedKey", func(t *testing.T) {
		items, err := tmpl.IncludePattern("provider/(?P<key>.*).json.tmpl", nil)
		require.NoError(t, err)
		require.Len(t, items, 2)
		require.Equal(t, "a", items[0].Key)
		require.Equal(t, "setup/provider/a.json.tmpl", items[0].File)
		require.Equal(t, "a", items[0].Groups["key"])
		require.Equal(t, "a", items[0].Groups["1"])
	})

	t.Run("NumericGroup1", func(t *testing.T) {
		items, err := tmpl.IncludePattern("provider/(.*).json.tmpl", nil)
		require.NoError(t, err)
		require.Equal(t, "a", items[0].Key)
		require.Equal(t, "a", items[0].Groups["1"])
	})

	t.Run("StemFallback", func(t *testing.T) {
		items, err := tmpl.IncludePattern("provider/a.json.tmpl", nil)
		require.NoError(t, err)
		require.Len(t, items, 1)
		assert.Equal(t, "a.json", items[0].Key)
		assert.Empty(t, items[0].Groups)
	})

	t.Run("AnchoredFullMatch", func(t *testing.T) {
		// A name pattern matches only the full basename.
		items, err := tmpl.IncludePattern("provider/a", nil)
		require.NoError(t, err)
		assert.Empty(t, items)
	})

	t.Run("MultiLevelScope", func(t *testing.T) {
		// Split at the last "/" so the scope may carry a path.
		items, err := tmpl.IncludePattern("provider/sub/(?P<key>.*).json.tmpl", nil)
		require.NoError(t, err)
		require.Len(t, items, 1)
		assert.Equal(t, "c", items[0].Key)
	})

	t.Run("NoNamePart", func(t *testing.T) {
		for _, pat := range []string{"provider/", ""} {
			_, err := tmpl.IncludePattern(pat, nil)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "no name part")
		}
	})

	t.Run("MissingScope", func(t *testing.T) {
		_, err := tmpl.IncludePattern("nopedir/a.json.tmpl", nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "nopedir")
	})

	t.Run("SelfMatch", func(t *testing.T) {
		_, err := tmpl.IncludePattern(".*.tmpl", nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "shell itself")
	})

	t.Run("NoMatchesEmptySlice", func(t *testing.T) {
		items, err := tmpl.IncludePattern("provider/zzz.tmpl", nil)
		require.NoError(t, err)
		assert.Empty(t, items)
	})

	t.Run("MultiErrorsCollected", func(t *testing.T) {
		fsys["setup/provider/a.json.tmpl"] = &fstest.MapFile{Data: []byte("{{"), Mode: 0666}
		items, err := tmpl.IncludePattern("provider/.*.tmpl", nil)
		require.Error(t, err)
		require.Len(t, items, 1)
		assert.Contains(t, err.Error(), "a.json.tmpl")
	})
}

func TestIncludeShellJSON(t *testing.T) {
	fsys := fstest.MapFS{
		"setup/t.tmpl":                        {Data: []byte(`{"providers": { {{- range $i, $p := includeDir "provider/" . }}{{if $i}},{{end}}"{{ $p.Key }}": {{ $p.Value -}}{{end}}}}`)},
		"setup/provider/openrouter.json.tmpl": {Data: []byte(`{"baseUrl":"or","models":["a"]}`)},
		"setup/provider/scaleway.json.tmpl":   {Data: []byte(`{"baseUrl":"sw","models":["b"]}`)},
	}
	tmpl := newIncludeTmpl(t, fsys)

	t.Run("DirRangeSorted", func(t *testing.T) {
		var buf bytes.Buffer
		require.NoError(t, tmpl.Execute(nil, nil, &buf))
		var out struct {
			Providers map[string]any `json:"providers"`
		}
		require.NoError(t, json.Unmarshal(buf.Bytes(), &out))
		assert.Equal(t, []string{"openrouter.json", "scaleway.json"}, orderedKeys(out.Providers))
	})

	t.Run("PatternNamedKeyShell", func(t *testing.T) {
		fsys["setup/t2.tmpl"] = &fstest.MapFile{Data: []byte(`{"providers": { {{- range $i, $p := includePattern "provider/(?P<key>.*).json.tmpl" . }}{{if $i}},{{end}}"{{ $p.Key }}": {{ $p.Value -}}{{end}}}}`), Mode: 0666}
		tmpl, err := render.Parse(fsys, "setup/t2.tmpl", render.Delims{})
		require.NoError(t, err)
		var buf bytes.Buffer
		require.NoError(t, tmpl.Execute(nil, nil, &buf))
		var out struct {
			Providers map[string]any `json:"providers"`
		}
		require.NoError(t, json.Unmarshal(buf.Bytes(), &out))
		assert.Equal(t, []string{"openrouter", "scaleway"}, orderedKeys(out.Providers))
	})

	t.Run("ErrorSurfacesToExecute", func(t *testing.T) {
		fsys["setup/t3.tmpl"] = &fstest.MapFile{Data: []byte(`{{ includeDir "nope/" . }}`), Mode: 0666}
		tmpl, err := render.Parse(fsys, "setup/t3.tmpl", render.Delims{})
		require.NoError(t, err)
		var buf bytes.Buffer
		err = tmpl.Execute(nil, nil, &buf)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "includeDir")
	})
}
