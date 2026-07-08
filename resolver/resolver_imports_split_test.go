package resolver

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/parser/basetypes"
)

func TestResolveExtern_MalformedFallsBackToExternal(t *testing.T) {
	g := graph_memory.New()
	r := New(g)
	e := &basetypes.Edge{To: "unresolved::extern::bad", FilePath: "a.go"}
	stats := &ResolveStats{}

	r.resolveExtern(e, "bad", stats)

	assert.Equal(t, "external::bad", e.To)
	assert.Equal(t, 1, stats.External)
}

func TestResolveTypeOrFunc_PrefersSameDirType(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "pkg/a.go::Thing", Kind: basetypes.KindType, Name: "Thing", FilePath: "pkg/a.go"})
	g.AddNode(&basetypes.Node{ID: "other/b.go::Thing", Kind: basetypes.KindType, Name: "Thing", FilePath: "other/b.go"})
	r := New(g)
	e := &basetypes.Edge{FilePath: "pkg/c.go"}
	stats := &ResolveStats{}

	r.resolveTypeOrFunc(e, "Thing", stats)

	assert.Equal(t, "pkg/a.go::Thing", e.To)
	assert.Equal(t, 1, stats.Resolved)
}
