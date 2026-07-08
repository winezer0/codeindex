package langspec

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/parser/languages"
	"github.com/winezer0/codeindex/parser/tsmgr"

	"github.com/winezer0/codeindex/parser/basetypes"
	"github.com/winezer0/codeindex/parser/config"
)

func TestSubprocessExtractor_FailingCommandDegradesToFileNode(t *testing.T) {
	ext := NewSubprocessExtractor(config.ExtractorPluginSpec{
		Language:   "ml",
		Extensions: []string{".ml"},
		Command:    "definitely-not-a-real-command-for-gortex-tests",
	}, nil)

	res, err := ext.Extract("e.ml", []byte("x\ny\n"))
	require.NoError(t, err)
	require.Len(t, res.Nodes, 1)
	assert.Equal(t, basetypes.KindFile, res.Nodes[0].Kind)
	assert.Empty(t, res.Edges)
}

func TestSubprocessExtractor_BadJSONDegradesToFileNode(t *testing.T) {
	ext := NewSubprocessExtractor(config.ExtractorPluginSpec{
		Language:   "ml",
		Extensions: []string{".ml"},
		Command:    "go",
		Args:       []string{"env", "GOMOD"},
	}, nil)

	res, err := ext.Extract("b.ml", []byte("x"))
	require.NoError(t, err)
	require.Len(t, res.Nodes, 1)
	assert.Equal(t, basetypes.KindFile, res.Nodes[0].Kind)
}

func TestSubprocessExtractor_MissingCommandReturnsFileNode(t *testing.T) {
	ext := NewSubprocessExtractor(config.ExtractorPluginSpec{
		Language:   "ml",
		Extensions: []string{".ml"},
	}, nil)

	res, err := ext.Extract("empty.ml", []byte("x"))
	require.NoError(t, err)
	require.Len(t, res.Nodes, 1)
	assert.Equal(t, basetypes.KindFile, res.Nodes[0].Kind)
	assert.Empty(t, res.Edges)
}

func TestRegisterExtractorPlugins_SkipsInvalidAndCollisions(t *testing.T) {
	reg := tsmgr.NewRegistry()
	reg.Register(languages.NewGoExtractor())

	RegisterExtractorPlugins(reg, []config.ExtractorPluginSpec{
		{Language: "", Extensions: []string{".x"}, Command: "cat"},
		{Language: "x", Extensions: nil, Command: "cat"},
		{Language: "x", Extensions: []string{".x"}, Command: ""},
		{Language: "go", Extensions: []string{".golang"}, Command: "cat"},
		{Language: "mygo", Extensions: []string{".go"}, Command: "cat"},
		{Language: "ml", Extensions: []string{".ml"}, Command: "cat"},
	}, nil)

	_, hasML := reg.GetByLanguage("ml")
	assert.True(t, hasML)
	_, hasMygo := reg.GetByLanguage("mygo")
	assert.False(t, hasMygo)
	e, ok := reg.GetByLanguage("go")
	require.True(t, ok)
	assert.Equal(t, "go", e.Language())
}
