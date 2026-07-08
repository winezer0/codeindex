//go:build !windows

package langspec

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/parser/basetypes"
	"github.com/winezer0/codeindex/parser/config"
)

func shFor(language, ext, script string) config.ExtractorPluginSpec {
	return config.ExtractorPluginSpec{
		Language:   language,
		Extensions: []string{ext},
		Command:    "sh",
		Args:       []string{"-c", script},
	}
}

func TestSubprocessExtractor_EmitsNodesAndEdges(t *testing.T) {
	const json = `{"nodes":[` +
		`{"id":"foo.ml::main","kind":"function","name":"main","start_line":3,"end_line":9,"meta":{"k":"v"}}` +
		`],"edges":[` +
		`{"from":"foo.ml","to":"foo.ml::main","kind":"defines","line":3}` +
		`]}`
	ext := NewSubprocessExtractor(shFor("ml", ".ml", "cat >/dev/null; printf '%s' '"+json+"'"), nil)

	res, err := ext.Extract("foo.ml", []byte("let\nx\nmain () = ()\n"))
	require.NoError(t, err)
	require.NotNil(t, res)
	require.GreaterOrEqual(t, len(res.Nodes), 2)
	assert.Equal(t, basetypes.KindFile, res.Nodes[0].Kind)
	assert.Equal(t, "foo.ml", res.Nodes[0].ID)
	assert.Equal(t, "ml", res.Nodes[0].Language)

	fn := res.Nodes[1]
	assert.Equal(t, "foo.ml::main", fn.ID)
	assert.Equal(t, basetypes.KindFunction, fn.Kind)
	assert.Equal(t, "main", fn.Name)
	assert.Equal(t, 3, fn.StartLine)
	assert.Equal(t, 9, fn.EndLine)
	assert.Equal(t, "ml", fn.Language)
	assert.Equal(t, "v", fn.Meta["k"])

	require.Len(t, res.Edges, 1)
	assert.Equal(t, "foo.ml", res.Edges[0].From)
	assert.Equal(t, "foo.ml::main", res.Edges[0].To)
	assert.Equal(t, basetypes.EdgeDefines, res.Edges[0].Kind)
}

func TestSubprocessExtractor_SynthesizesMissingID(t *testing.T) {
	const json = `{"nodes":[{"kind":"type","name":"Widget"}]}`
	ext := NewSubprocessExtractor(shFor("ml", ".ml", "cat >/dev/null; printf '%s' '"+json+"'"), nil)

	res, err := ext.Extract("w.ml", []byte("x"))
	require.NoError(t, err)
	require.Len(t, res.Nodes, 2)
	assert.Equal(t, "w.ml::Widget", res.Nodes[1].ID)
}

func TestSubprocessExtractor_DropsInvalidKind(t *testing.T) {
	const json = `{"nodes":[` +
		`{"id":"bad","kind":"not_a_real_kind","name":"x"},` +
		`{"id":"good","kind":"function","name":"y"}` +
		`]}`
	ext := NewSubprocessExtractor(shFor("ml", ".ml", "cat >/dev/null; printf '%s' '"+json+"'"), nil)

	res, err := ext.Extract("z.ml", []byte("x"))
	require.NoError(t, err)
	require.Len(t, res.Nodes, 2)
	assert.Equal(t, "good", res.Nodes[1].ID)
}
