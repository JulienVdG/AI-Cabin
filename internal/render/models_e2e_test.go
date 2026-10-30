// models_e2e renders the agent-pi models.json shell (provider-*.json.tmpl)
// from the embedded fragments and asserts the result is valid JSON with the
// expected provider shape.
package render_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"github.com/JulienVdG/AI-Cabin/internal/embedded"
	"github.com/JulienVdG/AI-Cabin/internal/render"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestModelsShellE2E(t *testing.T) {
	fsys, err := embedded.Fragments()
	require.NoError(t, err)
	tmpl, err := render.Parse(fsys, "agent-pi/setup/models.json.tmpl", render.Delims{})
	require.NoError(t, err)
	// profile vars used by the scaleway provider (baseUrl + apiKey).
	vars := map[string]string{
		"SCW_PROJECT_ID": "p1",
		"PI_VERSION":     "v1.0.0",
	}
	var buf bytes.Buffer
	err = tmpl.Execute(vars, map[string]any{}, &buf)
	require.NoError(t, err)
	out := buf.Bytes()
	fmt.Fprintln(os.Stderr, "OUTPUT:", string(out))
	var js map[string]any
	require.NoError(t, json.Unmarshal(out, &js))
	providers := js["providers"].(map[string]any)
	scaleway := providers["scaleway"].(map[string]any)
	assert.Equal(t, "https://api.scaleway.ai/p1/v1", scaleway["baseUrl"])
	assert.Equal(t, "${SCW_SECRET_KEY}", scaleway["apiKey"])
	assert.Equal(t, "openai-completions", scaleway["api"])
	models := scaleway["models"].([]any)
	assert.GreaterOrEqual(t, len(models), 4)
}
