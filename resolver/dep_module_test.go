package resolver

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// addDepNode is a tiny helper to materialise a dep module contract
// node the way GoModExtractor + commitInlinedContractToGraph would.
func addDepNode(t *testing.T, g graph_store.Store, repoPrefix, modulePath string) {
	t.Helper()
	g.AddNode(&basetypes.Node{
		ID: basetypes.ToNode{
			NodeKind:   basetypes.KindModule,
			Name:       modulePath,
			Package:    modulePath,
			RepoPrefix: repoPrefix,
			Origin:     basetypes.OriginExt,
			IsResolved: true,
		}.ToString(),
		Kind:       basetypes.KindContract,
		Name:       modulePath,
		FilePath:   repoPrefix + "/go.mod",
		Language:   "contract",
		RepoPrefix: repoPrefix,
	})
}

// Sub-package import: importing a path under a declared module's
// directory should resolve to the dep::<module> contract node.
// This is the original bug — internal/parser/tsitter/sql/sql.go
// imports "github.com/gortexhq/tree-sitter-sql/bindings/go" and
// dep::github.com/gortexhq/tree-sitter-sql had zero incoming edges.
func TestResolveAll_DepBridge_SubPackageImport(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "repo/internal/x.go", Kind: basetypes.KindFile, Name: "x.go", FilePath: "repo/internal/x.go", Language: "go", RepoPrefix: "repo"})
	addDepNode(t, g, "repo", "github.com/foo/bar")

	importEdge := &basetypes.Edge{
		From:       "repo/internal/x.go",
		To:         "unresolved::import::github.com/foo/bar/sub/pkg",
		Kind:       basetypes.EdgeImports,
		SourceFile: "repo/internal/x.go",
		Line:       3,
	}
	g.AddEdge(importEdge)

	r := New(g)
	stats := r.ResolveAll()

	assert.Equal(t, 1, stats.Resolved)
	assert.Equal(t, basetypes.ToNode{NodeKind: basetypes.KindModule, Name: "github.com/foo/bar", Package: "github.com/foo/bar", RepoPrefix: "repo", Origin: basetypes.OriginExt, IsResolved: true}.ToString(), importEdge.To)
}

// Bare import equal to the module path also resolves to the dep node.
func TestResolveAll_DepBridge_BareModuleImport(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "repo/x.go", Kind: basetypes.KindFile, Name: "x.go", FilePath: "repo/x.go", Language: "go", RepoPrefix: "repo"})
	addDepNode(t, g, "repo", "github.com/foo/bar")

	e := &basetypes.Edge{From: "repo/x.go", To: "unresolved::import::github.com/foo/bar", Kind: basetypes.EdgeImports, SourceFile: "repo/x.go", Line: 3}
	g.AddEdge(e)

	r := New(g)
	stats := r.ResolveAll()

	assert.Equal(t, 1, stats.Resolved)
	assert.Equal(t, basetypes.ToNode{NodeKind: basetypes.KindModule, Name: "github.com/foo/bar", Package: "github.com/foo/bar", RepoPrefix: "repo", Origin: basetypes.OriginExt, IsResolved: true}.ToString(), e.To)
}

// When a parent module and a nested module are both declared, the
// longer (more specific) module path must win — otherwise importing
// "github.com/aws/aws-sdk-go-v2/service/s3/types" would attribute to
// the parent aws-sdk-go-v2 dep instead of the s3 sub-module dep.
func TestResolveAll_DepBridge_LongestPrefixWins(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "repo/x.go", Kind: basetypes.KindFile, Name: "x.go", FilePath: "repo/x.go", Language: "go", RepoPrefix: "repo"})
	addDepNode(t, g, "repo", "github.com/aws/aws-sdk-go-v2")
	addDepNode(t, g, "repo", "github.com/aws/aws-sdk-go-v2/service/s3")

	e := &basetypes.Edge{From: "repo/x.go", To: "unresolved::import::github.com/aws/aws-sdk-go-v2/service/s3/types", Kind: basetypes.EdgeImports, SourceFile: "repo/x.go", Line: 3}
	g.AddEdge(e)

	r := New(g)
	stats := r.ResolveAll()

	assert.Equal(t, 1, stats.Resolved)
	assert.Equal(t, basetypes.ToNode{NodeKind: basetypes.KindModule, Name: "github.com/aws/aws-sdk-go-v2/service/s3", Package: "github.com/aws/aws-sdk-go-v2/service/s3", RepoPrefix: "repo", Origin: basetypes.OriginExt, IsResolved: true}.ToString(), e.To)
}

// A module path is a prefix only when the next character is '/' or
// the strings are equal — `foo/bar` must not satisfy import `foo/barbaz`.
func TestResolveAll_DepBridge_NoFalsePositivePathComponent(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "repo/x.go", Kind: basetypes.KindFile, Name: "x.go", FilePath: "repo/x.go", Language: "go", RepoPrefix: "repo"})
	addDepNode(t, g, "repo", "github.com/foo/bar")

	e := &basetypes.Edge{From: "repo/x.go", To: "unresolved::import::github.com/foo/barbaz", Kind: basetypes.EdgeImports, SourceFile: "repo/x.go", Line: 3}
	g.AddEdge(e)

	r := New(g)
	stats := r.ResolveAll()

	// Should fall through to external::, not match dep::.../bar.
	assert.Equal(t, 0, stats.Resolved)
	assert.Equal(t, 1, stats.External)
	assert.Equal(t, basetypes.ToNode{NodeKind: basetypes.KindImport, Name: "github.com/foo/barbaz", Package: "github.com/foo/barbaz", Origin: basetypes.OriginExt, IsResolved: true}.ToString(), e.To)
}

// A dep declared by repo A's go.mod must not satisfy an import in
// repo B even if the module path matches — each go.mod scopes its
// own dep nodes.
func TestResolveAll_DepBridge_RepoScoped(t *testing.T) {
	g := graph_memory.New()
	// File lives in repoB; dep node lives under repoA.
	g.AddNode(&basetypes.Node{ID: "repoB/x.go", Kind: basetypes.KindFile, Name: "x.go", FilePath: "repoB/x.go", Language: "go", RepoPrefix: "repoB"})
	addDepNode(t, g, "repoA", "github.com/foo/bar")

	e := &basetypes.Edge{From: "repoB/x.go", To: "unresolved::import::github.com/foo/bar", Kind: basetypes.EdgeImports, SourceFile: "repoB/x.go", Line: 3}
	g.AddEdge(e)

	r := New(g)
	stats := r.ResolveAll()

	assert.Equal(t, 0, stats.Resolved)
	assert.Equal(t, 1, stats.External)
	assert.Equal(t, basetypes.ToNode{NodeKind: basetypes.KindImport, Name: "github.com/foo/bar", Package: "github.com/foo/bar", Origin: basetypes.OriginExt, IsResolved: true}.ToString(), e.To)
}

// Same coverage on the cross-repo resolver: caller in repoB with a
// dep declared by repoA must not bridge; caller in the dep's own
// repo must.
func TestCrossRepoResolveAll_DepBridge(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "repoA/x.go", Kind: basetypes.KindFile, Name: "x.go", FilePath: "repoA/x.go", Language: "go", RepoPrefix: "repoA"})
	g.AddNode(&basetypes.Node{ID: "repoB/y.go", Kind: basetypes.KindFile, Name: "y.go", FilePath: "repoB/y.go", Language: "go", RepoPrefix: "repoB"})
	addDepNode(t, g, "repoA", "github.com/foo/bar")

	bridged := &basetypes.Edge{From: "repoA/x.go", To: "unresolved::import::github.com/foo/bar/sub", Kind: basetypes.EdgeImports, SourceFile: "repoA/x.go", Line: 3}
	g.AddEdge(bridged)
	stranded := &basetypes.Edge{From: "repoB/y.go", To: "unresolved::import::github.com/foo/bar/sub", Kind: basetypes.EdgeImports, SourceFile: "repoB/y.go", Line: 3}
	g.AddEdge(stranded)

	cr := NewCrossRepo(g)
	stats := cr.ResolveAll()

	require.NotNil(t, stats)
	assert.Equal(t, basetypes.ToNode{NodeKind: basetypes.KindModule, Name: "github.com/foo/bar", Package: "github.com/foo/bar", RepoPrefix: "repoA", Origin: basetypes.OriginExt, IsResolved: true}.ToString(), bridged.To, "caller in dep's own repo bridges")
	assert.Equal(t, basetypes.ToNode{NodeKind: basetypes.KindImport, Name: "github.com/foo/bar/sub", Package: "github.com/foo/bar/sub", Origin: basetypes.OriginExt, IsResolved: true}.ToString(), stranded.To, "caller in foreign repo stays external")
}
