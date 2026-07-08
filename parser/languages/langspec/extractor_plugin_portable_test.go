package langspec

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/parser/basetypes"
	"github.com/winezer0/codeindex/parser/config"
)

type pluginDoc struct {
	Nodes []map[string]any `json:"nodes"`
	Edges []map[string]any `json:"edges"`
}

func writeJSONDoc(t *testing.T, doc pluginDoc) string {
	t.Helper()
	f, err := os.CreateTemp("", "gortex-plugin-doc-*.json")
	require.NoError(t, err)
	enc := json.NewEncoder(f)
	require.NoError(t, enc.Encode(doc))
	require.NoError(t, f.Close())
	t.Cleanup(func() { _ = os.Remove(f.Name()) })
	return f.Name()
}

func catLikeCommand(path string) (string, []string) {
	if filepath.Separator == '\\' {
		return "powershell", []string{"-NoProfile", "-Command", "Get-Content -Raw -- '" + path + "'"}
	}
	return "cat", []string{path}
}

func TestSubprocessExtractor_ParsesJSONFromPortableCommand(t *testing.T) {
	path := writeJSONDoc(t, pluginDoc{
		Nodes: []map[string]any{{
			"id":         "foo.ml::main",
			"kind":       "function",
			"name":       "main",
			"start_line": 3,
			"end_line":   9,
			"meta":       map[string]any{"k": "v"},
		}},
		Edges: []map[string]any{{
			"from": "foo.ml",
			"to":   "foo.ml::main",
			"kind": "defines",
			"line": 3,
		}},
	})
	cmd, args := catLikeCommand(path)
	ext := NewSubprocessExtractor(config.ExtractorPluginSpec{
		Language:   "ml",
		Extensions: []string{".ml"},
		Command:    cmd,
		Args:       args,
	}, nil)

	res, err := ext.Extract("foo.ml", []byte("let\nx\nmain () = ()\n"))
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(res.Nodes), 2)
	assert.Equal(t, "foo.ml::main", res.Nodes[1].ID)
	assert.Equal(t, basetypes.KindFunction, res.Nodes[1].Kind)
	require.Len(t, res.Edges, 1)
	assert.Equal(t, basetypes.EdgeDefines, res.Edges[0].Kind)
}

func TestSubprocessExtractor_SynthesizesMissingIDPortable(t *testing.T) {
	path := writeJSONDoc(t, pluginDoc{
		Nodes: []map[string]any{{
			"kind": "type",
			"name": "Widget",
		}},
	})
	cmd, args := catLikeCommand(path)
	ext := NewSubprocessExtractor(config.ExtractorPluginSpec{
		Language:   "ml",
		Extensions: []string{".ml"},
		Command:    cmd,
		Args:       args,
	}, nil)

	res, err := ext.Extract("w.ml", []byte("x"))
	require.NoError(t, err)
	require.Len(t, res.Nodes, 2)
	assert.Equal(t, "w.ml::Widget", res.Nodes[1].ID)
}

func TestSubprocessExtractor_DropsInvalidKindPortable(t *testing.T) {
	path := writeJSONDoc(t, pluginDoc{
		Nodes: []map[string]any{
			{"id": "bad", "kind": "not_a_real_kind", "name": "x"},
			{"id": "good", "kind": "function", "name": "y"},
		},
	})
	cmd, args := catLikeCommand(path)
	ext := NewSubprocessExtractor(config.ExtractorPluginSpec{
		Language:   "ml",
		Extensions: []string{".ml"},
		Command:    cmd,
		Args:       args,
	}, nil)

	res, err := ext.Extract("z.ml", []byte("x"))
	require.NoError(t, err)
	require.Len(t, res.Nodes, 2)
	assert.Equal(t, "good", res.Nodes[1].ID)
}
