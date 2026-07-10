package resolver

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

func TestAttributeGoBuiltins_FunctionCall(t *testing.T) {
	g := graph_memory.New()
	owner := "pkg/foo.go::Run"
	g.AddNode(&basetypes.Node{ID: owner, Kind: basetypes.KindFunction, Name: "Run", FilePath: "pkg/foo.go", Language: "go"})
	edge := &basetypes.Edge{From: owner, To: "unresolved::append", Kind: basetypes.EdgeArgOf, SourceFile: "pkg/foo.go", Line: 5}
	g.AddEdge(edge)

	New(g).attributeGoBuiltins()

	assert.Equal(t, "NODE::[builtin]::[append]::[]::[0]::[0]::[Language:go]::[Origin:std]", edge.To,
		"call to `append` must retarget onto NODE::[builtin]::[append]::[]::[0]::[0]::[Language:go]::[Origin:std]")
	n := g.GetNode("NODE::[builtin]::[append]::[]::[0]::[0]::[Language:go]::[Origin:std]")
	require.NotNil(t, n, "KindBuiltin node must be materialised")
	assert.Equal(t, basetypes.KindBuiltin, n.Kind)
	assert.Equal(t, "append", n.Name)
	assert.Equal(t, "go", n.Language)
	assert.Equal(t, true, n.Meta["builtin"])
	assert.Equal(t, "func", n.Meta["builtin_kind"])
}

func TestAttributeGoBuiltins_Type(t *testing.T) {
	g := graph_memory.New()
	owner := "pkg/foo.go::Handler"
	g.AddNode(&basetypes.Node{ID: owner, Kind: basetypes.KindFunction, Name: "Handler", FilePath: "pkg/foo.go", Language: "go"})

	paramID := owner + "#param:s"
	g.AddNode(&basetypes.Node{ID: paramID, Kind: basetypes.KindParam, Name: "s", FilePath: "pkg/foo.go", Language: "go"})
	edge := &basetypes.Edge{From: paramID, To: "unresolved::string", Kind: basetypes.EdgeTypedAs, SourceFile: "pkg/foo.go", Line: 1}
	g.AddEdge(edge)

	New(g).attributeGoBuiltins()

	assert.Equal(t, "NODE::[builtin]::[string]::[]::[0]::[0]::[Package:type]::[Language:go]::[Origin:std]", edge.To,
		"typed_as `string` must retarget onto NODE::[builtin]::[string]::[]::[0]::[0]::[Package:type]::[Language:go]::[Origin:std]")
	n := g.GetNode("NODE::[builtin]::[string]::[]::[0]::[0]::[Package:type]::[Language:go]::[Origin:std]")
	require.NotNil(t, n)
	assert.Equal(t, basetypes.KindBuiltin, n.Kind)
	assert.Equal(t, "type", n.Meta["builtin_kind"])
}

func TestAttributeGoBuiltins_DedupedAcrossManyEdges(t *testing.T) {
	g := graph_memory.New()
	owner := "pkg/foo.go::F"
	g.AddNode(&basetypes.Node{ID: owner, Kind: basetypes.KindFunction, Name: "F", FilePath: "pkg/foo.go", Language: "go"})

	// Many calls to len from the same function.
	for i := 1; i <= 5; i++ {
		g.AddEdge(&basetypes.Edge{From: owner, To: "unresolved::len", Kind: basetypes.EdgeArgOf, SourceFile: "pkg/foo.go", Line: i})
	}

	New(g).attributeGoBuiltins()

	// Exactly one KindBuiltin node should be created regardless of
	// how many edges referenced it.
	count := 0
	for n := range g.NodesByKind(basetypes.KindBuiltin) {
		if n.ID == "NODE::[builtin]::[len]::[]::[0]::[0]::[Language:go]::[Origin:std]" {
			count++
		}
	}
	assert.Equal(t, 1, count, "exactly one KindBuiltin per unique builtin")
}

func TestAttributeGoBuiltins_NonGoLeftAlone(t *testing.T) {
	g := graph_memory.New()
	// A Python source emitting a reference to `len` (Python builtin)
	// — must NOT get attributed to Go's `len` builtin.
	owner := "pkg/app.py::process"
	g.AddNode(&basetypes.Node{ID: owner, Kind: basetypes.KindFunction, Name: "process", FilePath: "pkg/app.py", Language: "python"})
	edge := &basetypes.Edge{From: owner, To: "unresolved::len", Kind: basetypes.EdgeArgOf, SourceFile: "pkg/app.py", Line: 1}
	g.AddEdge(edge)

	New(g).attributeGoBuiltins()

	assert.Equal(t, "unresolved::len", edge.To,
		"Python source must NOT cross-bind to Go's len builtin")
}

func TestAttributeGoBuiltins_UnknownNameLeftAlone(t *testing.T) {
	g := graph_memory.New()
	owner := "pkg/foo.go::F"
	g.AddNode(&basetypes.Node{ID: owner, Kind: basetypes.KindFunction, Name: "F", FilePath: "pkg/foo.go", Language: "go"})
	edge := &basetypes.Edge{From: owner, To: "unresolved::myCustomFunc", Kind: basetypes.EdgeArgOf, SourceFile: "pkg/foo.go", Line: 1}
	g.AddEdge(edge)

	New(g).attributeGoBuiltins()

	assert.Equal(t, "unresolved::myCustomFunc", edge.To,
		"non-builtin names must stay unresolved")
}

func TestAttributeGoBuiltins_QualifiedShapeLeftAlone(t *testing.T) {
	g := graph_memory.New()
	owner := "pkg/foo.go::F"
	g.AddNode(&basetypes.Node{ID: owner, Kind: basetypes.KindFunction, Name: "F", FilePath: "pkg/foo.go", Language: "go"})

	// `*.len` is qualified — leave to other passes.
	edge := &basetypes.Edge{From: owner, To: "unresolved::*.len", Kind: basetypes.EdgeArgOf, SourceFile: "pkg/foo.go", Line: 1}
	g.AddEdge(edge)

	New(g).attributeGoBuiltins()

	assert.Equal(t, "unresolved::*.len", edge.To, "qualified `*.len` shape must be left alone")
}
