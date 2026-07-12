package resolver

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

// These tests pin the post-fix contract of the per-repo Resolver: it
// resolves names *intra-repo only*. A name that matches solely in
// another repo is left unresolved for CrossRepoResolver — which alone
// carries the import-reachability + workspace-boundary evidence needed
// to cross a repo line. The old behaviour ("first function named X
// anywhere in the graph") is the M3 cross-repo false-positive bug.

func TestResolver_FunctionCallStaysIntraRepo(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "repoA/a.go::Caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "repoA/a.go", Language: "go", RepoPrefix: "repoA", PkgName: "repoA"})
	// Only match for `Helper` lives in repoB.
	g.AddNode(&basetypes.Node{ID: "repoB/b.go::Helper", Kind: basetypes.KindFunction, Name: "Helper", FilePath: "repoB/b.go", Language: "go", RepoPrefix: "repoB", PkgName: "repoB"})

	edge := &basetypes.Edge{From: "repoA/a.go::Caller", To: "UNRS::Helper", Kind: basetypes.EdgeCalls, SourceFile: "repoA/a.go", Line: 5}
	g.AddEdge(edge)

	New(g).ResolveAll()

	assert.Equal(t, "UNRS::Helper", edge.To, "per-repo Resolver must not resolve a name-only match across repos")
	assert.False(t, edge.CrossRepo)
}

func TestResolver_FunctionCallResolvesSameRepo(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "repoA/a.go::Caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "repoA/a.go", Language: "go", RepoPrefix: "repoA", PkgName: "repoA"})
	g.AddNode(&basetypes.Node{ID: "repoA/b.go::Helper", Kind: basetypes.KindFunction, Name: "Helper", FilePath: "repoA/b.go", Language: "go", RepoPrefix: "repoA", PkgName: "repoA"})
	// Decoy in another repo — must be ignored.
	g.AddNode(&basetypes.Node{ID: "repoB/b.go::Helper", Kind: basetypes.KindFunction, Name: "Helper", FilePath: "repoB/b.go", Language: "go", RepoPrefix: "repoB", PkgName: "repoB"})

	edge := &basetypes.Edge{From: "repoA/a.go::Caller", To: "UNRS::Helper", Kind: basetypes.EdgeCalls, SourceFile: "repoA/a.go", Line: 5}
	g.AddEdge(edge)

	New(g).ResolveAll()

	assert.Equal(t, "repoA/b.go::Helper", edge.To)
	assert.False(t, edge.CrossRepo)
}

// An extends edge must never resolve to a function or method — the bug
// that let `type EdgeKind string` "extend" a method named `string`.
func TestResolver_ExtendsNeverMatchesFunction(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "repoA/a.go::EdgeKind", Kind: basetypes.KindType, Name: "EdgeKind", FilePath: "repoA/a.go", Language: "go", RepoPrefix: "repoA", PkgName: "repoA"})
	// A function whose name collides with the extends target.
	g.AddNode(&basetypes.Node{ID: "repoA/a.go::string", Kind: basetypes.KindFunction, Name: "string", FilePath: "repoA/a.go", Language: "go", RepoPrefix: "repoA", PkgName: "repoA"})

	edge := &basetypes.Edge{From: "repoA/a.go::EdgeKind", To: "UNRS::string", Kind: basetypes.EdgeExtends, SourceFile: "repoA/a.go", Line: 1}
	g.AddEdge(edge)

	New(g).ResolveAll()

	assert.Equal(t, "UNRS::string", edge.To, "extends must not land on a function candidate")
}

func TestResolver_ExtendsResolvesToSameRepoType(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "repoA/a.go::Child", Kind: basetypes.KindType, Name: "Child", FilePath: "repoA/a.go", Language: "go", RepoPrefix: "repoA", PkgName: "repoA"})
	g.AddNode(&basetypes.Node{ID: "repoA/b.go::Base", Kind: basetypes.KindType, Name: "Base", FilePath: "repoA/b.go", Language: "go", RepoPrefix: "repoA", PkgName: "repoA"})
	// Cross-repo type of the same name — must be ignored by the per-repo Resolver.
	g.AddNode(&basetypes.Node{ID: "repoB/b.go::Base", Kind: basetypes.KindType, Name: "Base", FilePath: "repoB/b.go", Language: "go", RepoPrefix: "repoB", PkgName: "repoB"})

	edge := &basetypes.Edge{From: "repoA/a.go::Child", To: "UNRS::Base", Kind: basetypes.EdgeExtends, SourceFile: "repoA/a.go", Line: 1}
	g.AddEdge(edge)

	New(g).ResolveAll()

	assert.Equal(t, "repoA/b.go::Base", edge.To)
}

// InferImplements must not pair a type with a same-method-set interface
// in another repo — structural matching across repos is coincidental
// (every type with String() would "implement" every Stringer shape).
func TestInferImplements_RepoGated(t *testing.T) {
	g := graph_memory.New()

	// repoA type with method M.
	g.AddNode(&basetypes.Node{ID: "repoA/a.go::Impl", Kind: basetypes.KindType, Name: "Impl", FilePath: "repoA/a.go", RepoPrefix: "repoA", PkgName: "repoA"})
	g.AddNode(&basetypes.Node{ID: "repoA/a.go::Impl.M", Kind: basetypes.KindMethod, Name: "M", FilePath: "repoA/a.go", RepoPrefix: "repoA", PkgName: "repoA"})
	g.AddEdge(&basetypes.Edge{From: "repoA/a.go::Impl.M", To: "repoA/a.go::Impl", Kind: basetypes.EdgeMemberOf, SourceFile: "repoA/a.go", Line: 1})

	// Same-method-set interface in repoB — must NOT be paired.
	g.AddNode(&basetypes.Node{ID: "repoB/b.go::Iface", Kind: basetypes.KindInterface, Name: "Iface", FilePath: "repoB/b.go", RepoPrefix: "repoB", PkgName: "repoB", Meta: map[string]any{"methods": []string{"M"}}})
	// Same-method-set interface in repoA — SHOULD be paired.
	g.AddNode(&basetypes.Node{ID: "repoA/c.go::IfaceA", Kind: basetypes.KindInterface, Name: "IfaceA", FilePath: "repoA/c.go", RepoPrefix: "repoA", PkgName: "repoA", Meta: map[string]any{"methods": []string{"M"}}})

	added := New(g).InferImplements()
	assert.Equal(t, 1, added, "exactly one same-repo implements edge expected")

	// Verify the edge is Impl -> IfaceA (same repo), not Impl -> Iface (cross repo).
	var toCross, toSame bool
	for _, e := range g.GetOutEdges("repoA/a.go::Impl") {
		if e.Kind != basetypes.EdgeImplements {
			continue
		}
		switch e.To {
		case "repoB/b.go::Iface":
			toCross = true
		case "repoA/c.go::IfaceA":
			toSame = true
		}
	}
	assert.True(t, toSame, "same-repo interface must be implemented")
	assert.False(t, toCross, "cross-repo interface must NOT be implemented")
}
