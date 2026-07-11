package resolver

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

func TestBindGenericParamRefs_RewritesTRefToTParam(t *testing.T) {
	g := graph_memory.New()
	owner := "pkg/foo.go::Map"
	g.AddNode(&basetypes.Node{ID: owner, Kind: basetypes.KindFunction, Name: "Map", FilePath: "pkg/foo.go", Language: "go"})

	tparamID := owner + "#tparam:T"
	g.AddNode(&basetypes.Node{ID: tparamID, Kind: basetypes.KindGenericParam, Name: "T", FilePath: "pkg/foo.go", Language: "go"})
	g.AddEdge(&basetypes.Edge{From: tparamID, To: owner, Kind: basetypes.EdgeMemberOf})

	// `var x T` inside Map's body — EdgeTypedAs from a local-ish
	// source to the unresolved-T target.
	from := owner + "#local:x@+3"
	g.AddNode(&basetypes.Node{ID: from, Kind: basetypes.KindLocal, Name: "x", FilePath: "pkg/foo.go", StartLine: 3, Language: "go"})
	g.AddEdge(&basetypes.Edge{From: from, To: owner, Kind: basetypes.EdgeMemberOf})
	edge := &basetypes.Edge{From: from, To: "UNRS::T", Kind: basetypes.EdgeTypedAs, Line: 3}
	g.AddEdge(edge)

	New(g).bindGenericParamRefs()
	assert.Equal(t, tparamID, edge.To, "var x T must bind to the function's KindGenericParam T")
}

func TestBindGenericParamRefs_OtherFunctionsLeftAlone(t *testing.T) {
	g := graph_memory.New()
	// Function A declares tparam T.
	a := "pkg/a.go::A"
	g.AddNode(&basetypes.Node{ID: a, Kind: basetypes.KindFunction, Name: "A", FilePath: "pkg/a.go", Language: "go"})
	g.AddNode(&basetypes.Node{ID: a + "#tparam:T", Kind: basetypes.KindGenericParam, Name: "T", FilePath: "pkg/a.go", Language: "go"})
	g.AddEdge(&basetypes.Edge{From: a + "#tparam:T", To: a, Kind: basetypes.EdgeMemberOf})

	// Function B has its OWN body and references `T`, but doesn't
	// declare it. Pass must NOT bind to A's tparam.
	b := "pkg/b.go::B"
	g.AddNode(&basetypes.Node{ID: b, Kind: basetypes.KindFunction, Name: "B", FilePath: "pkg/b.go", Language: "go"})
	edge := &basetypes.Edge{From: b, To: "UNRS::T", Kind: basetypes.EdgeReferences, Line: 1}
	g.AddEdge(edge)

	New(g).bindGenericParamRefs()
	assert.Equal(t, "UNRS::T", edge.To, "must not cross-bind to another function's tparam")
}

func TestBindGenericParamRefs_QualifiedShapesIgnored(t *testing.T) {
	g := graph_memory.New()
	owner := "pkg/foo.go::F"
	g.AddNode(&basetypes.Node{ID: owner, Kind: basetypes.KindFunction, Name: "F", FilePath: "pkg/foo.go", Language: "go"})
	g.AddNode(&basetypes.Node{ID: owner + "#tparam:T", Kind: basetypes.KindGenericParam, Name: "T", FilePath: "pkg/foo.go", Language: "go"})
	g.AddEdge(&basetypes.Edge{From: owner + "#tparam:T", To: owner, Kind: basetypes.EdgeMemberOf})

	keep := []*basetypes.Edge{
		{From: owner, To: "UNRS::*.T", Kind: basetypes.EdgeReferences, Line: 1},
		{From: owner, To: "UNRS::pkg.T", Kind: basetypes.EdgeReferences, Line: 2},
	}
	for _, e := range keep {
		g.AddEdge(e)
	}
	New(g).bindGenericParamRefs()
	for _, e := range keep {
		assert.True(t,
			e.To == "UNRS::*.T" || e.To == "UNRS::pkg.T",
			"qualified shape %q must be left alone", e.To,
		)
	}
}
