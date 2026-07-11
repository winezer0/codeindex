package resolver

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// extNode creates a unified-format external function node ID for testing.
func extNode(name, pkg string) string {
	return basetypes.ToNode{
		NodeKind:   basetypes.KindFunction,
		Name:       name,
		PkgName:    pkg,
		Origin:     basetypes.OriginExt,
		Language:   "go",
		IsResolved: true,
	}.ToString()
}

// stdNode creates a unified-format stdlib function node ID for testing.
func stdNode(name, pkg string) string {
	return basetypes.ToNode{
		NodeKind:   basetypes.KindFunction,
		Name:       name,
		PkgName:    pkg,
		Origin:     basetypes.OriginStd,
		Language:   "go",
		IsResolved: true,
	}.ToString()
}

// outCallTarget returns the To of the single call/reference out-edge of
// nodeID (the tests below give each caller exactly one).
func outCallTarget(g graph_store.Store, nodeID string) string {
	for _, e := range g.GetOutEdges(nodeID) {
		if e.Kind == basetypes.EdgeCalls || e.Kind == basetypes.EdgeReferences {
			return e.To
		}
	}
	return ""
}

func TestSynthesizeExternalCallsForFiles(t *testing.T) {
	g := graph_memory.New()
	// app.go calls an external dependency.
	g.AddNode(&basetypes.Node{ID: "app.go::run", Kind: basetypes.KindFunction, Name: "run", FilePath: "app.go", Language: "go"})
	g.AddEdge(&basetypes.Edge{From: "app.go::run", To: extNode("Charge", "github.com/stripe/stripe-go"), Kind: basetypes.EdgeCalls, SourceFile: "app.go", Line: 10})
	// other.go also calls an external dependency — it must be untouched
	// by a file-scoped pass over app.go alone.
	g.AddNode(&basetypes.Node{ID: "other.go::f", Kind: basetypes.KindFunction, Name: "f", FilePath: "other.go", Language: "go"})
	g.AddEdge(&basetypes.Edge{From: "other.go::f", To: extNode("New", "github.com/aws/aws-sdk-go"), Kind: basetypes.EdgeCalls, SourceFile: "other.go", Line: 5})

	n := SynthesizeExternalCallsForFiles(g, true, []string{"app.go"})
	assert.Equal(t, 1, n, "only app.go's external call is synthesized")

	want := externalCallNodeID("dep", "github.com/stripe/stripe-go")
	assert.Equal(t, want, outCallTarget(g, "app.go::run"), "app.go's edge retargeted onto the synthetic node")
	require.NotNil(t, g.GetNode(want), "synthetic external node materialised")

	assert.Equal(t, extNode("New", "github.com/aws/aws-sdk-go"), outCallTarget(g, "other.go::f"),
		"a file outside the scope keeps its raw external terminal")
}

func TestSynthesizeExternalCallsForFiles_StdlibFiltered(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "app.go::run", Kind: basetypes.KindFunction, Name: "run", FilePath: "app.go", Language: "go"})
	g.AddEdge(&basetypes.Edge{From: "app.go::run", To: stdNode("Sprintf", "fmt"), Kind: basetypes.EdgeCalls, SourceFile: "app.go", Line: 3})
	// A stdlib hop is noise — not synthesized.
	assert.Equal(t, 0, SynthesizeExternalCallsForFiles(g, true, []string{"app.go"}))
	assert.Equal(t, stdNode("Sprintf", "fmt"), outCallTarget(g, "app.go::run"))
}

func TestSynthesizeExternalCallsForFiles_GatedAndEmpty(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "app.go::run", Kind: basetypes.KindFunction, Name: "run", FilePath: "app.go", Language: "go"})
	g.AddEdge(&basetypes.Edge{From: "app.go::run", To: extNode("Z", "github.com/x/y"), Kind: basetypes.EdgeCalls, SourceFile: "app.go", Line: 1})

	assert.Equal(t, 0, SynthesizeExternalCallsForFiles(g, false, []string{"app.go"}), "disabled is a no-op")
	assert.Equal(t, 0, SynthesizeExternalCallsForFiles(g, true, nil), "no files is a no-op")
	// Untouched in both cases.
	assert.Equal(t, extNode("Z", "github.com/x/y"), outCallTarget(g, "app.go::run"))
}

// TestSynthesizeExternalCalls_Equivalence pins that the file-scoped pass
// over every file produces the same result as the full pass on a graph
// where all external calls live in known files.
func TestSynthesizeExternalCalls_Equivalence(t *testing.T) {
	build := func() graph_store.Store {
		g := graph_memory.New()
		g.AddNode(&basetypes.Node{ID: "a.go::f", Kind: basetypes.KindFunction, Name: "f", FilePath: "a.go", Language: "go"})
		g.AddEdge(&basetypes.Edge{From: "a.go::f", To: extNode("Z", "github.com/x/y"), Kind: basetypes.EdgeCalls, SourceFile: "a.go", Line: 1})
		g.AddNode(&basetypes.Node{ID: "b.go::g", Kind: basetypes.KindFunction, Name: "g", FilePath: "b.go", Language: "go"})
		g.AddEdge(&basetypes.Edge{From: "b.go::g", To: extNode("svc.internal/api", "svc.internal/api"), Kind: basetypes.EdgeReferences, SourceFile: "b.go", Line: 2})
		return g
	}
	full := build()
	scoped := build()
	nf := SynthesizeExternalCalls(full, true)
	ns := SynthesizeExternalCallsForFiles(scoped, true, []string{"a.go", "b.go"})
	assert.Equal(t, nf, ns)
	assert.Equal(t, outCallTarget(full, "a.go::f"), outCallTarget(scoped, "a.go::f"))
	assert.Equal(t, outCallTarget(full, "b.go::g"), outCallTarget(scoped, "b.go::g"))
}
