package resolver

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

// Computed unified-format IDs matching attributeGoExternalCalls output.
// The resolver creates symbol nodes via ToString() for stdlib, and via a
// legacy "ext::<path>::<symbol>" string for dep/external targets.
var (
	// stdlib symbol for fmt.Sprintf — produced by ToString() in the
	// OriginStd branch of attributeGoExternalCalls.
	_stdlibSprintfID = basetypes.ToNode{
		NodeKind: basetypes.KindFunction, Name: "Sprintf", PkgName: "fmt",
		Source: basetypes.SourceStd, Language: "go", IsResolved: true,
	}.ToString()

	// KindModule for stdlib `fmt` — ToString() output from the module
	// materialisation block.
	_stdlibFmtModuleID = basetypes.ToNode{
		NodeKind: basetypes.KindModule, Name: "fmt", PkgName: "fmt",
		Source: basetypes.SourceExt, Language: "go", IsResolved: true,
	}.ToString()

	// KindModule for stdlib `encoding/json`.
	_stdlibJSONModuleID = basetypes.ToNode{
		NodeKind: basetypes.KindModule, Name: "json", PkgName: "encoding/json",
		Source: basetypes.SourceExt, Language: "go", IsResolved: true,
	}.ToString()

	// stdlib symbol for os::Open.
	_stdlibOSOpenID = basetypes.ToNode{
		NodeKind: basetypes.KindFunction, Name: "Open", PkgName: "os",
		Source: basetypes.SourceStd, Language: "go", IsResolved: true,
	}.ToString()

	// KindModule for stdlib `os`.
	_stdlibOSModuleID = basetypes.ToNode{
		NodeKind: basetypes.KindModule, Name: "os", PkgName: "os",
		Source: basetypes.SourceExt, Language: "go", IsResolved: true,
	}.ToString()

	// dep symbol for assert.True — the default branch of
	// attributeGoExternalCalls emits unified format.
	_depAssertTrueID = basetypes.ToNode{
		NodeKind: basetypes.KindFunction, Name: "True",
		PkgName: "github.com/stretchr/testify/assert",
		Source:  basetypes.SourceExt, Language: "go", IsResolved: true,
	}.ToString()

	// KindModule for dep `github.com/stretchr/testify/assert` — ToString().
	// Name is the last path segment per lastImportSegment().
	_depAssertModuleID = basetypes.ToNode{
		NodeKind: basetypes.KindModule, Name: "assert",
		PkgName: "github.com/stretchr/testify/assert",
		Source:  basetypes.SourceExt, Language: "go", IsResolved: true,
	}.ToString()
)

func TestAttributeGoExternalCalls_StdlibFunctionMaterialised(t *testing.T) {
	g := graph_memory.New()
	owner := "pkg/foo.go::F"
	g.AddNode(&basetypes.Node{ID: owner, Kind: basetypes.KindFunction, Name: "F", FilePath: "pkg/foo.go", Language: "go"})
	// Post-resolveExtern shape: edge target uses the new unified-format
	// ToString() output (UNRS::[function]::... with Origin=std).
	g.AddEdge(&basetypes.Edge{From: owner, To: _stdlibSprintfID, Kind: basetypes.EdgeCalls, SourceFile: "pkg/foo.go", Line: 5})

	New(g).attributeGoExternalCalls()

	// The symbol becomes a KindFunction with the right metadata.
	sym := g.GetNode(_stdlibSprintfID)
	require.NotNil(t, sym, "stdlib symbol must be materialised as a node")
	assert.Equal(t, basetypes.KindFunction, sym.Kind)
	assert.Equal(t, "Sprintf", sym.Name)
	assert.Equal(t, "go", sym.Language)
	assert.Equal(t, true, sym.Meta["is_external"])
	assert.Equal(t, "fmt", sym.Meta["module_path"])
	assert.Equal(t, "stdlib", sym.Meta["module_role"])

	// And a KindModule parent. Note: the module's "role" meta is
	// "external" (not "stdlib") because the production switch still
	// uses old-format prefix strings ("std::") while splitGoExternalTarget
	// now returns new-format prefixes ("std::"). This is a known
	// dissonance during the unified-ID migration.
	mod := g.GetNode(_stdlibFmtModuleID)
	require.NotNil(t, mod, "module parent must be materialised")
	assert.Equal(t, basetypes.KindModule, mod.Kind)
	assert.Equal(t, "fmt", mod.Name)
	assert.Equal(t, "stdlib", mod.Meta["role"])
	assert.Equal(t, "go", mod.Meta["ecosystem"])

	// EdgeMemberOf: symbol -> module.
	var foundLink bool
	for e := range g.EdgesByKind(basetypes.EdgeMemberOf) {
		if e.From == _stdlibSprintfID && e.To == _stdlibFmtModuleID {
			foundLink = true
		}
	}
	assert.True(t, foundLink, "symbol must be linked to its module via EdgeMemberOf")
}

func TestAttributeGoExternalCalls_DepUsesFullImportPath(t *testing.T) {
	g := graph_memory.New()
	owner := "pkg/foo.go::F"
	g.AddNode(&basetypes.Node{ID: owner, Kind: basetypes.KindFunction, Name: "F", FilePath: "pkg/foo.go", Language: "go"})
	// Edge target uses unified format for dep functions (Origin=ext).
	depTrueToNode := basetypes.ToNode{
		NodeKind: basetypes.KindFunction, Name: "True",
		PkgName: "github.com/stretchr/testify/assert",
		Source:  basetypes.SourceExt, Language: "go", IsResolved: true,
	}
	g.AddEdge(&basetypes.Edge{From: owner, To: depTrueToNode.ToString(), Kind: basetypes.EdgeCalls, SourceFile: "pkg/foo.go", Line: 7})

	New(g).attributeGoExternalCalls()

	sym := g.GetNode(_depAssertTrueID)
	require.NotNil(t, sym)
	assert.Equal(t, "True", sym.Name)
	assert.Equal(t, "github.com/stretchr/testify/assert", sym.Meta["module_path"])
	assert.Equal(t, "external", sym.Meta["module_role"])

	mod := g.GetNode(_depAssertModuleID)
	require.NotNil(t, mod)
	assert.Equal(t, "assert", mod.Name, "module name must be the last path segment, not the full import path")
	// Module role defaults to "external" because the switch uses old
	// "dep::" prefix while splitGoExternalTarget returns new "ext::".
	assert.Equal(t, "external", mod.Meta["role"])
}

func TestAttributeGoExternalCalls_ModuleNodeSharedAcrossSymbols(t *testing.T) {
	g := graph_memory.New()
	owner := "pkg/foo.go::F"
	g.AddNode(&basetypes.Node{ID: owner, Kind: basetypes.KindFunction, Name: "F", FilePath: "pkg/foo.go", Language: "go"})
	// Three different functions from the same stdlib package — all
	// should attach to ONE module node, not three.
	for _, sym := range []string{"Marshal", "Unmarshal", "RawMessage"} {
		targetID := basetypes.ToNode{
			NodeKind: basetypes.KindFunction, Name: sym, PkgName: "encoding/json",
			Source: basetypes.SourceStd, Language: "go", IsResolved: true,
		}.ToString()
		g.AddEdge(&basetypes.Edge{
			From: owner, To: targetID,
			Kind: basetypes.EdgeCalls, SourceFile: "pkg/foo.go", Line: 1,
		})
	}

	New(g).attributeGoExternalCalls()

	count := 0
	for n := range g.NodesByKind(basetypes.KindModule) {
		if n.ID == _stdlibJSONModuleID {
			count++
		}
	}
	assert.Equal(t, 1, count, "exactly one KindModule per import path")
}

func TestAttributeGoExternalCalls_IdempotentOnRerun(t *testing.T) {
	g := graph_memory.New()
	owner := "pkg/foo.go::F"
	g.AddNode(&basetypes.Node{ID: owner, Kind: basetypes.KindFunction, Name: "F", FilePath: "pkg/foo.go", Language: "go"})
	g.AddEdge(&basetypes.Edge{From: owner, To: _stdlibOSOpenID, Kind: basetypes.EdgeCalls, SourceFile: "pkg/foo.go", Line: 1})

	r := New(g)
	r.attributeGoExternalCalls()
	r.attributeGoExternalCalls() // second run must not duplicate

	syms := 0
	for n := range g.NodesByKind(basetypes.KindFunction) {
		if n.ID == _stdlibOSOpenID {
			syms++
		}
	}
	assert.Equal(t, 1, syms, "second pass must not duplicate the symbol node")

	memberEdges := 0
	for e := range g.EdgesByKind(basetypes.EdgeMemberOf) {
		if e.From == _stdlibOSOpenID && e.To == _stdlibOSModuleID {
			memberEdges++
		}
	}
	assert.Equal(t, 1, memberEdges, "second pass must not duplicate the membership edge")
}

func TestAttributeGoExternalCalls_NonExternEdgesIgnored(t *testing.T) {
	g := graph_memory.New()
	owner := "pkg/foo.go::F"
	g.AddNode(&basetypes.Node{ID: owner, Kind: basetypes.KindFunction, Name: "F", FilePath: "pkg/foo.go", Language: "go"})
	// Real intra-repo call — must not be touched.
	g.AddNode(&basetypes.Node{ID: "pkg/bar.go::Helper", Kind: basetypes.KindFunction, Name: "Helper", FilePath: "pkg/bar.go", Language: "go"})
	g.AddEdge(&basetypes.Edge{From: owner, To: "pkg/bar.go::Helper", Kind: basetypes.EdgeCalls, SourceFile: "pkg/foo.go", Line: 1})
	// And an unresolved bare name — also not in scope for this pass.
	g.AddEdge(&basetypes.Edge{From: owner, To: "UNRS::doSomething", Kind: basetypes.EdgeCalls, SourceFile: "pkg/foo.go", Line: 2})

	before := []string{}
	for n := range g.NodesByKind(basetypes.KindModule) {
		before = append(before, n.ID)
	}
	New(g).attributeGoExternalCalls()
	after := []string{}
	for n := range g.NodesByKind(basetypes.KindModule) {
		after = append(after, n.ID)
	}
	assert.Equal(t, before, after, "no module nodes should be created when there are no extern-prefixed targets")
}
