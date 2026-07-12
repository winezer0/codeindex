package resolver

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
	"pgregory.net/rapid"
)

// --- Unit tests for CrossRepoResolver (Task 7.1) ---

// wireImport adds a resolved EdgeImports edge from callerFile into a
// file node in targetRepo, plus the target file node itself. This is
// the import-reachability *evidence* CrossRepoResolver now requires
// before it will resolve a name-only call across a repo boundary —
// without it, a bare name like `Helper` could land on any repo that
// happens to define a `Helper`, which is the exact name-collision
// false-positive class this guards against.
func wireImport(g graph_store.Store, callerFile, targetRepo, targetFile string) {
	g.AddNode(&basetypes.Node{
		ID: targetFile, Kind: basetypes.KindFile, Name: targetFile,
		FilePath: targetFile, Language: "go", RepoPrefix: targetRepo, PkgName: targetRepo,
	})
	g.AddEdge(&basetypes.Edge{
		From: callerFile, To: targetFile,
		Kind: basetypes.EdgeImports, SourceFile: callerFile, Line: 1,
	})
}

func TestCrossRepoResolveAll_SameRepoPreferred(t *testing.T) {
	g := graph_memory.New()

	// Repo A: caller and a target function.
	g.AddNode(&basetypes.Node{ID: "repoA/pkg/a.go::Caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "repoA/pkg/a.go", Language: "go", RepoPrefix: "repoA", PkgName: "repoA"})
	g.AddNode(&basetypes.Node{ID: "repoA/pkg/b.go::Helper", Kind: basetypes.KindFunction, Name: "Helper", FilePath: "repoA/pkg/b.go", Language: "go", RepoPrefix: "repoA", PkgName: "repoA"})

	// Repo B: same-named function.
	g.AddNode(&basetypes.Node{ID: "repoB/lib/c.go::Helper", Kind: basetypes.KindFunction, Name: "Helper", FilePath: "repoB/lib/c.go", Language: "go", RepoPrefix: "repoB", PkgName: "repoB"})

	edge := &basetypes.Edge{From: "repoA/pkg/a.go::Caller", To: unresolvedPrefix + "Helper", Kind: basetypes.EdgeCalls, SourceFile: "repoA/pkg/a.go", Line: 5}
	g.AddEdge(edge)

	cr := NewCrossRepo(g)
	stats := cr.ResolveAll()

	assert.Equal(t, 1, stats.Resolved)
	assert.Equal(t, 0, stats.CrossRepoEdges)
	assert.Equal(t, "repoA/pkg/b.go::Helper", edge.To)
	assert.False(t, edge.CrossRepo)
}

// With an import edge proving repoA reaches repoB, the cross-repo
// fallback resolves — this is the legitimate cross-repo call case.
func TestCrossRepoResolveAll_CrossRepoFallback(t *testing.T) {
	g := graph_memory.New()

	// Repo A: caller, no matching function.
	g.AddNode(&basetypes.Node{ID: "repoA/pkg/a.go::Caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "repoA/pkg/a.go", Language: "go", RepoPrefix: "repoA", PkgName: "repoA"})

	// Repo B: target function.
	g.AddNode(&basetypes.Node{ID: "repoB/lib/c.go::Helper", Kind: basetypes.KindFunction, Name: "Helper", FilePath: "repoB/lib/c.go", Language: "go", RepoPrefix: "repoB", PkgName: "repoB"})

	// Evidence: repoA's caller file imports repoB.
	wireImport(g, "repoA/pkg/a.go", "repoB", "repoB/lib/c.go")

	edge := &basetypes.Edge{From: "repoA/pkg/a.go::Caller", To: unresolvedPrefix + "Helper", Kind: basetypes.EdgeCalls, SourceFile: "repoA/pkg/a.go", Line: 5}
	g.AddEdge(edge)

	cr := NewCrossRepo(g)
	stats := cr.ResolveAll()

	assert.Equal(t, 1, stats.Resolved)
	assert.Equal(t, 1, stats.CrossRepoEdges)
	assert.Equal(t, "repoB/lib/c.go::Helper", edge.To)
	assert.True(t, edge.CrossRepo)
	assert.Equal(t, 1, stats.ByRepo["repoB"])
}

// Without an import edge, the SAME graph must NOT resolve the call
// across the repo boundary — it stays unresolved. This is the
// regression guard for the M3 false-positive class: a name-only match
// in a repo the caller never imports is never selected.
func TestCrossRepoResolveAll_RefusesUnreachableCrossRepo(t *testing.T) {
	g := graph_memory.New()

	g.AddNode(&basetypes.Node{ID: "repoA/pkg/a.go::Caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "repoA/pkg/a.go", Language: "go", RepoPrefix: "repoA", PkgName: "repoA"})
	g.AddNode(&basetypes.Node{ID: "repoB/lib/c.go::Helper", Kind: basetypes.KindFunction, Name: "Helper", FilePath: "repoB/lib/c.go", Language: "go", RepoPrefix: "repoB", PkgName: "repoB"})
	edge := &basetypes.Edge{From: "repoA/pkg/a.go::Caller", To: unresolvedPrefix + "Helper", Kind: basetypes.EdgeCalls, SourceFile: "repoA/pkg/a.go", Line: 5}
	g.AddEdge(edge)

	cr := NewCrossRepo(g)
	stats := cr.ResolveAll()

	assert.Equal(t, 0, stats.Resolved)
	assert.Equal(t, 0, stats.CrossRepoEdges)
	assert.Equal(t, unresolvedPrefix+"Helper", edge.To, "no import edge → must stay unresolved")
	assert.False(t, edge.CrossRepo)
}

func TestCrossRepoResolveAll_Unresolvable(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "repoA/a.go::Foo", Kind: basetypes.KindFunction, Name: "Foo", FilePath: "repoA/a.go", Language: "go", RepoPrefix: "repoA", PkgName: "repoA"})

	edge := &basetypes.Edge{From: "repoA/a.go::Foo", To: unresolvedPrefix + "NonExistent", Kind: basetypes.EdgeCalls, SourceFile: "repoA/a.go", Line: 5}
	g.AddEdge(edge)

	cr := NewCrossRepo(g)
	stats := cr.ResolveAll()

	assert.Equal(t, 0, stats.Resolved)
	assert.Equal(t, 1, stats.Unresolved)
}

func TestCrossRepoResolveAll_ImportCrossRepo(t *testing.T) {
	g := graph_memory.New()

	g.AddNode(&basetypes.Node{ID: "repoA/main.go", Kind: basetypes.KindFile, Name: "main.go", FilePath: "repoA/main.go", Language: "go", RepoPrefix: "repoA", PkgName: "repoA"})
	g.AddNode(&basetypes.Node{ID: "repoB/utils/utils.go", Kind: basetypes.KindPackage, Name: "utils", QualName: "utils", FilePath: "repoB/utils/utils.go", Language: "go", RepoPrefix: "repoB", PkgName: "repoB"})

	edge := &basetypes.Edge{From: "repoA/main.go", To: unresolvedPrefix + "import::utils", Kind: basetypes.EdgeImports, SourceFile: "repoA/main.go", Line: 3}
	g.AddEdge(edge)

	cr := NewCrossRepo(g)
	stats := cr.ResolveAll()

	assert.Equal(t, 1, stats.Resolved)
	assert.Equal(t, 1, stats.CrossRepoEdges)
	assert.Equal(t, "repoB/utils/utils.go", edge.To)
	assert.True(t, edge.CrossRepo)
}

func TestCrossRepoResolveAll_MethodCrossRepo(t *testing.T) {
	g := graph_memory.New()

	g.AddNode(&basetypes.Node{ID: "repoA/pkg/a.go::Caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "repoA/pkg/a.go", Language: "go", RepoPrefix: "repoA", PkgName: "repoA"})
	g.AddNode(&basetypes.Node{ID: "repoB/lib/b.go::Server.Start", Kind: basetypes.KindMethod, Name: "Start", FilePath: "repoB/lib/b.go", Language: "go", RepoPrefix: "repoB", PkgName: "repoB"})

	// Evidence: repoA's caller file imports repoB.
	wireImport(g, "repoA/pkg/a.go", "repoB", "repoB/lib/b.go")

	edge := &basetypes.Edge{From: "repoA/pkg/a.go::Caller", To: unresolvedPrefix + "*.Start", Kind: basetypes.EdgeCalls, SourceFile: "repoA/pkg/a.go", Line: 10}
	g.AddEdge(edge)

	cr := NewCrossRepo(g)
	stats := cr.ResolveAll()

	assert.Equal(t, 1, stats.Resolved)
	assert.Equal(t, 1, stats.CrossRepoEdges)
	assert.Equal(t, "repoB/lib/b.go::Server.Start", edge.To)
	assert.True(t, edge.CrossRepo)
}

// A method call into a repo the caller never imports must stay
// unresolved — the receiver-type name alone is not evidence the call
// crosses to that particular repo.
func TestCrossRepoResolveAll_RefusesUnreachableMethodCall(t *testing.T) {
	g := graph_memory.New()

	g.AddNode(&basetypes.Node{ID: "repoA/pkg/a.go::Caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "repoA/pkg/a.go", Language: "go", RepoPrefix: "repoA", PkgName: "repoA"})
	g.AddNode(&basetypes.Node{ID: "repoB/lib/b.go::Server.Start", Kind: basetypes.KindMethod, Name: "Start", FilePath: "repoB/lib/b.go", Language: "go", RepoPrefix: "repoB", PkgName: "repoB"})

	edge := &basetypes.Edge{From: "repoA/pkg/a.go::Caller", To: unresolvedPrefix + "*.Start", Kind: basetypes.EdgeCalls, SourceFile: "repoA/pkg/a.go", Line: 10}
	g.AddEdge(edge)

	cr := NewCrossRepo(g)
	stats := cr.ResolveAll()

	assert.Equal(t, 0, stats.Resolved)
	assert.Equal(t, unresolvedPrefix+"*.Start", edge.To)
	assert.False(t, edge.CrossRepo)
}

func TestCrossRepoResolveForRepo(t *testing.T) {
	g := graph_memory.New()

	// Repo A: caller with unresolved edge.
	g.AddNode(&basetypes.Node{ID: "repoA/a.go::Foo", Kind: basetypes.KindFunction, Name: "Foo", FilePath: "repoA/a.go", Language: "go", RepoPrefix: "repoA", PkgName: "repoA"})
	// Repo B: caller with unresolved edge + target.
	g.AddNode(&basetypes.Node{ID: "repoB/b.go::Bar", Kind: basetypes.KindFunction, Name: "Bar", FilePath: "repoB/b.go", Language: "go", RepoPrefix: "repoB", PkgName: "repoB"})
	g.AddNode(&basetypes.Node{ID: "repoB/b.go::Baz", Kind: basetypes.KindFunction, Name: "Baz", FilePath: "repoB/b.go", Language: "go", RepoPrefix: "repoB", PkgName: "repoB"})

	// Evidence: repoA's file imports repoB.
	wireImport(g, "repoA/a.go", "repoB", "repoB/b.go")

	edgeA := &basetypes.Edge{From: "repoA/a.go::Foo", To: unresolvedPrefix + "Baz", Kind: basetypes.EdgeCalls, SourceFile: "repoA/a.go", Line: 5}
	edgeB := &basetypes.Edge{From: "repoB/b.go::Bar", To: unresolvedPrefix + "Foo", Kind: basetypes.EdgeCalls, SourceFile: "repoB/b.go", Line: 5}
	g.AddEdge(edgeA)
	g.AddEdge(edgeB)

	cr := NewCrossRepo(g)

	// Resolve only repoA edges.
	stats := cr.ResolveForRepo("repoA")

	assert.Equal(t, 1, stats.Resolved)
	assert.Equal(t, 1, stats.CrossRepoEdges)
	assert.Equal(t, "repoB/b.go::Baz", edgeA.To)
	assert.True(t, edgeA.CrossRepo)

	// edgeB should still be unresolved.
	assert.Equal(t, unresolvedPrefix+"Foo", edgeB.To)
}

// --- Property test for Task 7.2 ---

// Feature: multi-repo-support, Property 10: Cross-repo resolution with same-repo preference
func TestPropertyCrossRepoResolutionSameRepoPreference(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		g := graph_memory.New()

		// Generate a function name.
		funcName := "Func" + rapid.StringMatching(`[A-Z][a-z]{2,8}`).Draw(rt, "funcName")

		// Generate two repo prefixes.
		repoA := "repo-" + rapid.StringMatching(`[a-z]{3,6}`).Draw(rt, "repoA")
		repoB := "repo-" + rapid.StringMatching(`[a-z]{3,6}`).Draw(rt, "repoB")
		// Ensure distinct repos.
		if repoA == repoB {
			repoB = repoB + "x"
		}

		// Decide whether the caller's repo has a same-repo match.
		hasSameRepoMatch := rapid.Bool().Draw(rt, "hasSameRepoMatch")

		// Always add the caller in repoA.
		callerFile := repoA + "/src/caller.go"
		callerID := callerFile + "::" + "Caller"
		g.AddNode(&basetypes.Node{
			ID: callerID, Kind: basetypes.KindFunction, Name: "Caller",
			FilePath: callerFile, Language: "go", RepoPrefix: repoA, PkgName: repoA,
		})

		// Always add the target in repoB (cross-repo candidate).
		crossRepoTargetID := repoB + "/lib/target.go::" + funcName
		g.AddNode(&basetypes.Node{
			ID: crossRepoTargetID, Kind: basetypes.KindFunction, Name: funcName,
			FilePath: repoB + "/lib/target.go", Language: "go", RepoPrefix: repoB, PkgName: repoB,
		})

		// Evidence: the caller's file imports repoB — without this the
		// cross-repo fallback is (correctly) refused.
		wireImport(g, callerFile, repoB, repoB+"/lib/target.go")

		// Optionally add a same-repo target in repoA.
		sameRepoTargetID := repoA + "/src/target.go::" + funcName
		if hasSameRepoMatch {
			g.AddNode(&basetypes.Node{
				ID: sameRepoTargetID, Kind: basetypes.KindFunction, Name: funcName,
				FilePath: repoA + "/src/target.go", Language: "go", RepoPrefix: repoA, PkgName: repoA,
			})
		}

		// Add unresolved edge from caller.
		edge := &basetypes.Edge{
			From: callerID, To: unresolvedPrefix + funcName,
			Kind: basetypes.EdgeCalls, SourceFile: callerFile, Line: 10,
		}
		g.AddEdge(edge)

		cr := NewCrossRepo(g)
		stats := cr.ResolveAll()

		require.Equal(rt, 1, stats.Resolved, "edge should be resolved")
		require.Equal(rt, 0, stats.Unresolved, "no edges should remain unresolved")

		if hasSameRepoMatch {
			// Same-repo match preferred.
			require.Equal(rt, sameRepoTargetID, edge.To,
				"same-repo match should be preferred")
			require.False(rt, edge.CrossRepo,
				"same-repo edge should not be marked cross-repo")
			require.Equal(rt, 0, stats.CrossRepoEdges,
				"no cross-repo edges when same-repo match exists")
		} else {
			// Cross-repo fallback — eligible because the caller imports repoB.
			require.Equal(rt, crossRepoTargetID, edge.To,
				"cross-repo target should be used when no same-repo match")
			require.True(rt, edge.CrossRepo,
				"cross-repo edge must have CrossRepo == true")
			require.Equal(rt, 1, stats.CrossRepoEdges,
				"one cross-repo edge expected")
			// Target ID should be a Qualified_Node_ID containing the target's PkgName.
			require.Contains(rt, edge.To, repoB+"/",
				"cross-repo target should use Qualified_Node_ID with target RepoPrefix")
		}
	})
}

// TestCrossRepoResolveAll_RefusesCrossWorkspaceNameCollision is the
// end-to-end regression guard for the M3 false-positive report: a
// caller in one workspace must never resolve a bare-name call to a
// same-named symbol in an unrelated workspace it does not import.
func TestCrossRepoResolveAll_RefusesCrossWorkspaceNameCollision(t *testing.T) {
	g := graph_memory.New()

	// Workspace "gortex": a type method named `string`.
	g.AddNode(&basetypes.Node{ID: "gortex/edge.go::EdgeKind", Kind: basetypes.KindType, Name: "EdgeKind", FilePath: "gortex/edge.go", Language: "go", PkgName: "gortex", WorkspaceID: "gortex"})
	g.AddNode(&basetypes.Node{ID: "gortex/edge.go::caller", Kind: basetypes.KindFunction, Name: "caller", FilePath: "gortex/edge.go", Language: "go", PkgName: "gortex", WorkspaceID: "gortex"})

	// Unrelated workspace "rcd": a method literally named `string`.
	g.AddNode(&basetypes.Node{ID: "rcd/models/bot.go::BotClass.string", Kind: basetypes.KindMethod, Name: "string", FilePath: "rcd/models/bot.go", Language: "go", PkgName: "rcd", WorkspaceID: "rcd"})

	// gortex calls something named `string` — no import into rcd.
	edge := &basetypes.Edge{From: "gortex/edge.go::caller", To: unresolvedPrefix + "string", Kind: basetypes.EdgeCalls, SourceFile: "gortex/edge.go", Line: 3}
	g.AddEdge(edge)

	cr := NewCrossRepo(g)
	stats := cr.ResolveAll()

	assert.Equal(t, 0, stats.CrossRepoEdges, "must not cross into an unimported, unrelated workspace")
	assert.Equal(t, unresolvedPrefix+"string", edge.To)
	assert.False(t, edge.CrossRepo)
}
