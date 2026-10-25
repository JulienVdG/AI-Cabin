package render_test

import (
	"bytes"
	"testing"
	"testing/fstest"

	"github.com/JulienVdG/AI-Cabin/internal/render"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// parseString parses a template from an in-memory single-file FS via the real render.Parse path.
func parseString(t *testing.T, name, content string) *render.Template {
	t.Helper()
	fsys := fstest.MapFS{name: {Data: []byte(content)}}
	tmpl, err := render.Parse(fsys, name, render.Delims{})
	require.NoError(t, err)
	return tmpl
}

func TestParse(t *testing.T) {
	t.Run("ValidTemplate", func(t *testing.T) {
		fsys := fstest.MapFS{"t.tmpl": {Data: []byte("hello {{.X}}")}}
		tmpl, err := render.Parse(fsys, "t.tmpl", render.Delims{})
		require.NoError(t, err)
		assert.NotNil(t, tmpl)
	})

	t.Run("InvalidSyntax", func(t *testing.T) {
		fsys := fstest.MapFS{"t.tmpl": {Data: []byte("{{.X")}}
		_, err := render.Parse(fsys, "t.tmpl", render.Delims{})
		require.Error(t, err)
	})

	t.Run("NameWithDirIsExecutable", func(t *testing.T) {
		// Regression: ParseFS names the parsed body by the file's base name, so a name with a directory
		// component left the returned template unexecutable ("incomplete or empty template").
		// Parse must return a template whose Execute works regardless of the name's path.
		fsys := fstest.MapFS{"base/deps/t.tmpl": {Data: []byte("hi {{.Vars.X}}")}}
		tmpl, err := render.Parse(fsys, "base/deps/t.tmpl", render.Delims{})
		require.NoError(t, err)
		var buf bytes.Buffer
		err = tmpl.Execute(map[string]string{"X": "v"}, nil, &buf)
		require.NoError(t, err)
		assert.Equal(t, "hi v", buf.String())
	})

	t.Run("MissingFile", func(t *testing.T) {
		_, err := render.Parse(fstest.MapFS{}, "missing.tmpl", render.Delims{})
		require.Error(t, err)
	})

	t.Run("CustomDelims", func(t *testing.T) {
		// Custom delims ({</>}) resolve the scaffold-time action while a standard {{.X}}
		// passes through literally (a Taskfile runtime var). This is the go_taskfile case: {<.project>}
		// is baked at copy time, {{.project}} is left for task to resolve at runtime.
		fsys := fstest.MapFS{"t.tmpl": {Data: []byte("baked={<.project>} runtime={{.project}}")}}
		tmpl, err := render.Parse(fsys, "t.tmpl", render.Delims{Left: "{<", Right: ">}"})
		require.NoError(t, err)
		var buf bytes.Buffer
		err = tmpl.Execute(nil, map[string]any{"project": "mysvc"}, &buf)
		require.NoError(t, err)
		assert.Equal(t, "baked=mysvc runtime={{.project}}", buf.String())
	})
}

func TestExecute(t *testing.T) {
	vars := map[string]string{"SCW_PROJECT_ID": "proj-123"}

	cases := []struct {
		name    string
		tmpl    string
		vars    map[string]string
		attrs   map[string]any
		wantOut string
		wantErr error
	}{
		{
			name:    "VarsNamespaced",
			tmpl:    "{{.Vars.SCW_PROJECT_ID}}",
			vars:    vars,
			wantOut: "proj-123",
		},
		{
			name:    "VarsAbsentNamespaced",
			tmpl:    "{{.Vars.MISSING}}",
			vars:    vars,
			wantOut: "<no value>",
			wantErr: render.ErrUndefinedVar,
		},
		{
			name:    "AttrsTopLevel",
			tmpl:    "{{.port}}",
			attrs:   map[string]any{"port": "3306"},
			wantOut: "3306",
		},
		{
			// Output is written even when a var is undefined: the broken render
			// reaches dst so the marker can be located.
			name:    "AttrAbsentWrittenWithMarker",
			tmpl:    "before {{.ABSENT}} after",
			wantOut: "before <no value> after",
			wantErr: render.ErrUndefinedVar,
		},
		{
			// {{if .X}} is falsy on an absent attr, no error.
			name:    "IfAbsentSkipsBlock",
			tmpl:    "{{if .ABSENT}}YES{{else}}NO{{end}}",
			wantOut: "NO",
		},
		{
			// default falls back to def on an absent key.
			name:    "DefaultOnAbsent",
			tmpl:    `{{default "x" .ABSENT}}`,
			wantOut: "x",
		},
		{
			// lower stringifies absent keys as the empty string: a comparison on a missing attr stays false instead of surfacing a marker.
			name:    "LowerOnAbsent",
			tmpl:    `{{eq (lower .ABSENT) "cmd"}}`,
			wantOut: "false",
		},
		{
			// lower stringifies a YAML boolean so its string alias compares equal — the case-insensitive attr values (web: true vs "true").
			name:    "LowerOnBool",
			tmpl:    `{{eq (lower .flag) "true"}}`,
			attrs:   map[string]any{"flag": true},
			wantOut: "true",
		},
		{
			name:    "DefaultOnValue",
			tmpl:    `{{default "x" .PRESENT}}`,
			attrs:   map[string]any{"PRESENT": "value"},
			wantOut: "value",
		},
		{
			name:    "DefaultOnEmpty",
			tmpl:    `{{default "x" .EMPTY}}`,
			attrs:   map[string]any{"EMPTY": ""},
			wantOut: "x",
		},
		{
			name: "AttrsRange",
			tmpl: "{{range .forwards}}{{.host}}:{{.port}} {{end}}",
			attrs: map[string]any{
				"forwards": []map[string]any{
					{"port": "3306", "host": "mariadb"},
					{"port": "8080", "host": "apache"},
				},
			},
			wantOut: "mariadb:3306 apache:8080 ",
		},
		{
			// "Vars" is reserved: rejected before execution, dst stays empty.
			name:    "ReservedAttrVarsRejected",
			tmpl:    "{{.port}}",
			attrs:   map[string]any{"Vars": "collides"},
			wantOut: "",
			wantErr: render.ErrReservedAttr,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tmpl := parseString(t, "t.tmpl", tc.tmpl)
			var buf bytes.Buffer
			err := tmpl.Execute(tc.vars, tc.attrs, &buf)

			assert.Equal(t, tc.wantOut, buf.String())
			if tc.wantErr != nil {
				assert.ErrorIs(t, err, tc.wantErr)
			} else {
				assert.NoError(t, err)
			}
		})
	}

	t.Run("ExecuteErrorPropagated", func(t *testing.T) {
		// A real template execution error (not a <no value> marker) is returned as-is, distinct from ErrUndefinedVar.
		tmpl := parseString(t, "t.tmpl", "{{index .forwards 99}}")
		attrs := map[string]any{"forwards": []map[string]any{{"host": "x"}}}
		var buf bytes.Buffer
		err := tmpl.Execute(nil, attrs, &buf)
		require.Error(t, err)
		assert.NotErrorIs(t, err, render.ErrUndefinedVar)
		assert.NotErrorIs(t, err, render.ErrReservedAttr)
	})
}

func TestRenderString(t *testing.T) {
	vars := map[string]string{"SCW_PROJECT_ID": "proj-1"}
	attrs := map[string]any{"host": "mariadb", "port": "3306"}

	t.Run("FilenameTemplating", func(t *testing.T) {
		out, err := render.RenderString("50-socat-{{.host}}-{{.port}}.sh", vars, attrs, render.Delims{})
		require.NoError(t, err)
		assert.Equal(t, "50-socat-mariadb-3306.sh", out)
	})

	t.Run("UndefinedVarReturnsPartial", func(t *testing.T) {
		out, err := render.RenderString("p-{{.host}}-{{.port}}", vars, map[string]any{"host": "mariadb"}, render.Delims{})
		require.ErrorIs(t, err, render.ErrUndefinedVar)
		assert.Equal(t, "p-mariadb-<no value>", out)
	})

	t.Run("NoTemplateVars", func(t *testing.T) {
		// A plain string with no {{ renders to itself.
		out, err := render.RenderString("models.json", vars, nil, render.Delims{})
		require.NoError(t, err)
		assert.Equal(t, "models.json", out)
	})

	t.Run("CustomDelims", func(t *testing.T) {
		// Custom delims resolve the {<.host>} action; the standard {{.port}} passes through literally (the consumer resolves it later).
		out, err := render.RenderString("50-socat-{<.host>}-{{.port}}.sh", vars, attrs, render.Delims{Left: "{<", Right: ">}"})
		require.NoError(t, err)
		assert.Equal(t, "50-socat-mariadb-{{.port}}.sh", out)
	})
}

func TestInclude(t *testing.T) {
	t.Run("RendersIncludedFileWithSharedDot", func(t *testing.T) {
		// dot is passed explicitly from the shell ({{ include ... . }}); the include file renders against the same context.
		fsys := fstest.MapFS{
			"setup/models.json.tmpl":     {Data: []byte(`{{ include "provider/a.json.tmpl" . }} {{.X}}`)},
			"setup/provider/a.json.tmpl": {Data: []byte(`{"p":"{{.Y}}"}`)},
		}
		tmpl, err := render.Parse(fsys, "setup/models.json.tmpl", render.Delims{})
		require.NoError(t, err)
		var buf bytes.Buffer
		err = tmpl.Execute(nil, map[string]any{"X": "outer", "Y": "inner"}, &buf)
		require.NoError(t, err)
		assert.Equal(t, `{"p":"inner"} outer`, buf.String())
	})

	t.Run("InheritsEntryDelims", func(t *testing.T) {
		// include files are parsed with the entry's delims, not the Go default.
		fsys := fstest.MapFS{
			"setup/t.tmpl":   {Data: []byte(`{< include "inc.tmpl" . >}`)},
			"setup/inc.tmpl": {Data: []byte(`{<.X>}`)},
		}
		tmpl, err := render.Parse(fsys, "setup/t.tmpl", render.Delims{Left: "{<", Right: ">}"})
		require.NoError(t, err)
		var buf bytes.Buffer
		err = tmpl.Execute(nil, map[string]any{"X": "v"}, &buf)
		require.NoError(t, err)
		assert.Equal(t, "v", buf.String())
	})

	t.Run("MissingFileIsAnError", func(t *testing.T) {
		fsys := fstest.MapFS{"setup/t.tmpl": {Data: []byte("x")}}
		tmpl, err := render.Parse(fsys, "setup/t.tmpl", render.Delims{})
		require.NoError(t, err)
		buf, err := tmpl.Include("nope.tmpl", nil)
		require.Error(t, err)
		assert.Nil(t, buf)
		assert.Contains(t, err.Error(), "nope.tmpl")
	})

	t.Run("ShellSelfMatchIsAnError", func(t *testing.T) {
		// an include that resolves to the shell itself is a cycle, not a no-op.
		fsys := fstest.MapFS{"setup/t.tmpl": {Data: []byte("x")}}
		tmpl, err := render.Parse(fsys, "setup/t.tmpl", render.Delims{})
		require.NoError(t, err)
		buf, err := tmpl.Include("t.tmpl", nil)
		require.Error(t, err)
		assert.Nil(t, buf)
	})

	t.Run("UndefinedVarInsideIncludeIsErrUndefinedVar", func(t *testing.T) {
		// the <no value> marker emitted inside the include flows through Value into the shell's output and is caught by the no-value scanner.
		fsys := fstest.MapFS{
			"setup/t.tmpl": {Data: []byte(`{{ include "i.tmpl" . }}`)},
			"setup/i.tmpl": {Data: []byte(`{{.MISSING}}`)},
		}
		tmpl, err := render.Parse(fsys, "setup/t.tmpl", render.Delims{})
		require.NoError(t, err)
		var buf bytes.Buffer
		err = tmpl.Execute(nil, nil, &buf)
		assert.ErrorIs(t, err, render.ErrUndefinedVar)
		assert.Equal(t, `<no value>`, buf.String())
	})
}
