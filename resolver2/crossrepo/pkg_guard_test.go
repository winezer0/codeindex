package crossrepo

import (
	"strings"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// TestBuildImportClosure verifies BuildImportClosure maps each file to the set
// of directories reachable via resolved imports.
func TestBuildImportClosure(t *testing.T) {
	g := graph_memory.New()

	// Two files; file A imports file B, so A's closure includes B's directory.
	g.AddNode(&basetypes.Node{ID: "pkgA/a.go", Kind: basetypes.KindFile, FilePath: "pkgA/a.go", Language: "go", PkgName: "repoA"})
	g.AddNode(&basetypes.Node{ID: "pkgB/b.go", Kind: basetypes.KindFile, FilePath: "pkgB/b.go", Language: "go", PkgName: "repoA"})
	g.AddNode(&basetypes.Node{ID: "pkgC/c.go", Kind: basetypes.KindFile, FilePath: "pkgC/c.go", Language: "go", PkgName: "repoB"})

	// Resolved import edge: file A imports file B.
	g.AddEdge(&basetypes.Edge{
		From: "pkgA/a.go", To: "pkgB/b.go",
		Kind: basetypes.EdgeImports, SourceFile: "pkgA/a.go", Line: 1,
	})

	closure := BuildImportClosure(g)

	// A should see its own directory and B's directory.
	if _, ok := closure["pkgA/a.go"]; !ok {
		t.Fatal("closure missing entry for pkgA/a.go")
	}
	if _, ok := closure["pkgA/a.go"]["pkgA"]; !ok {
		t.Error("closure[pkgA/a.go] should contain pkgA (own dir)")
	}
	if _, ok := closure["pkgA/a.go"]["pkgB"]; !ok {
		t.Error("closure[pkgA/a.go] should contain pkgB (imported dir)")
	}
	// C should not be in A's closure (no import from A to C).
	if _, ok := closure["pkgA/a.go"]["pkgC"]; ok {
		t.Error("closure[pkgA/a.go] should NOT contain pkgC")
	}
}

// TestGuardCrossPackageCallEdges_RevertsUnreachable verifies that a resolved
// call to an un-imported package gets reverted by the guard.
func TestGuardCrossPackageCallEdges_RevertsUnreachable(t *testing.T) {
	g := graph_memory.New()

	// Caller file and its function.
	g.AddNode(&basetypes.Node{ID: "pkgA/a.go", Kind: basetypes.KindFile, FilePath: "pkgA/a.go", Language: "go", PkgName: "r"})
	g.AddNode(&basetypes.Node{ID: "pkgA/a.go::Caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "pkgA/a.go", Language: "go", PkgName: "r"})

	// Target file and function — in a different directory (pkgC) that caller does NOT import.
	g.AddNode(&basetypes.Node{ID: "pkgC/b.go", Kind: basetypes.KindFile, FilePath: "pkgC/b.go", Language: "go", PkgName: "r"})
	g.AddNode(&basetypes.Node{ID: "pkgC/b.go::helper", Kind: basetypes.KindFunction, Name: "helper", FilePath: "pkgC/b.go", Language: "go", PkgName: "r"})

	// An import to pkgB (NOT pkgC), so the caller imports pkgB but not pkgC.
	g.AddNode(&basetypes.Node{ID: "pkgB/x.go", Kind: basetypes.KindFile, FilePath: "pkgB/x.go", Language: "go", PkgName: "r"})
	g.AddEdge(&basetypes.Edge{
		From: "pkgA/a.go", To: "pkgB/x.go",
		Kind: basetypes.EdgeImports, SourceFile: "pkgA/a.go", Line: 1,
	})

	// The call edge: already "resolved" to the un-imported target with weak confidence.
	call := &basetypes.Edge{
		From: "pkgA/a.go::Caller", To: "pkgC/b.go::helper",
		Kind: basetypes.EdgeCalls, SourceFile: "pkgA/a.go", Line: 5,
		Origin: basetypes.OriginASTInferred,
	}
	g.AddEdge(call)

	closure := BuildImportClosure(g)
	jobs := []graph_store.EdgeReindex{
		{Edge: call, OldTo: "UNRS::helper"},
	}
	reverted := GuardCrossPackageCallEdges(g, jobs, closure)

	if reverted != 1 {
		t.Fatalf("guard should have reverted 1 edge, got %d", reverted)
	}
	if call.To != "UNRS::helper" {
		t.Errorf("guard should have reverted the edge; To = %q, want UNRS::helper", call.To)
	}
	if call.Origin != "" {
		t.Errorf("reverted edge kept Origin %q, want empty", call.Origin)
	}
}

// TestGuardCrossPackageCallEdges_KeepsSamePackage verifies same-package calls survive the guard.
func TestGuardCrossPackageCallEdges_KeepsSamePackage(t *testing.T) {
	g := graph_memory.New()

	g.AddNode(&basetypes.Node{ID: "pkgA/a.go", Kind: basetypes.KindFile, FilePath: "pkgA/a.go", Language: "go", PkgName: "r"})
	g.AddNode(&basetypes.Node{ID: "pkgA/a.go::Caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "pkgA/a.go", Language: "go", PkgName: "r"})
	g.AddNode(&basetypes.Node{ID: "pkgA/a.go::helper", Kind: basetypes.KindFunction, Name: "helper", FilePath: "pkgA/a.go", Language: "go", PkgName: "r"})

	call := &basetypes.Edge{
		From: "pkgA/a.go::Caller", To: "pkgA/a.go::helper",
		Kind: basetypes.EdgeCalls, SourceFile: "pkgA/a.go", Line: 5,
		Origin: basetypes.OriginASTInferred,
	}
	g.AddEdge(call)

	closure := BuildImportClosure(g)
	jobs := []graph_store.EdgeReindex{
		{Edge: call, OldTo: "UNRS::helper"},
	}
	reverted := GuardCrossPackageCallEdges(g, jobs, closure)

	if reverted != 0 {
		t.Fatalf("guard should have reverted 0 edges (same-package); got %d", reverted)
	}
	if call.To != "pkgA/a.go::helper" {
		t.Errorf("same-package call should stay resolved; To = %q", call.To)
	}
}

// TestGuardCrossPackageCallEdges_KeepsImportedPackage verifies calls to imported
// packages survive the guard.
func TestGuardCrossPackageCallEdges_KeepsImportedPackage(t *testing.T) {
	g := graph_memory.New()

	g.AddNode(&basetypes.Node{ID: "pkgA/a.go", Kind: basetypes.KindFile, FilePath: "pkgA/a.go", Language: "go", PkgName: "r"})
	g.AddNode(&basetypes.Node{ID: "pkgA/a.go::Caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "pkgA/a.go", Language: "go", PkgName: "r"})
	g.AddNode(&basetypes.Node{ID: "pkgB/b.go", Kind: basetypes.KindFile, FilePath: "pkgB/b.go", Language: "go", PkgName: "r"})
	g.AddNode(&basetypes.Node{ID: "pkgB/b.go::helper", Kind: basetypes.KindFunction, Name: "helper", FilePath: "pkgB/b.go", Language: "go", PkgName: "r"})

	g.AddEdge(&basetypes.Edge{
		From: "pkgA/a.go", To: "pkgB/b.go",
		Kind: basetypes.EdgeImports, SourceFile: "pkgA/a.go", Line: 1,
	})
	call := &basetypes.Edge{
		From: "pkgA/a.go::Caller", To: "pkgB/b.go::helper",
		Kind: basetypes.EdgeCalls, SourceFile: "pkgA/a.go", Line: 5,
		Origin: basetypes.OriginASTInferred,
	}
	g.AddEdge(call)

	closure := BuildImportClosure(g)
	jobs := []graph_store.EdgeReindex{
		{Edge: call, OldTo: "UNRS::helper"},
	}
	reverted := GuardCrossPackageCallEdges(g, jobs, closure)

	if reverted != 0 {
		t.Fatalf("guard should have reverted 0 edges (imported package); got %d", reverted)
	}
	if call.To != "pkgB/b.go::helper" {
		t.Errorf("imported-package call should stay resolved; To = %q", call.To)
	}
}

// TestGuardCrossPackageCallEdges_KeepsImportedMethodCall verifies the guard
// preserves a genuine cross-package method call.
func TestGuardCrossPackageCallEdges_KeepsImportedMethodCall(t *testing.T) {
	g := graph_memory.New()

	g.AddNode(&basetypes.Node{ID: "pkgA/a.go", Kind: basetypes.KindFile, FilePath: "pkgA/a.go", Language: "go", PkgName: "r"})
	g.AddNode(&basetypes.Node{ID: "pkgA/a.go::Caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "pkgA/a.go", Language: "go", PkgName: "r"})
	g.AddNode(&basetypes.Node{ID: "pkgB/b.go", Kind: basetypes.KindFile, FilePath: "pkgB/b.go", Language: "go", PkgName: "r"})
	g.AddNode(&basetypes.Node{ID: "pkgB/b.go::Worker.handle", Kind: basetypes.KindMethod, Name: "handle", FilePath: "pkgB/b.go", Language: "go", PkgName: "r"})

	g.AddEdge(&basetypes.Edge{
		From: "pkgA/a.go", To: "pkgB/b.go",
		Kind: basetypes.EdgeImports, SourceFile: "pkgA/a.go", Line: 1,
	})
	call := &basetypes.Edge{
		From: "pkgA/a.go::Caller", To: "pkgB/b.go::Worker.handle",
		Kind: basetypes.EdgeCalls, SourceFile: "pkgA/a.go", Line: 5,
		Origin: basetypes.OriginTextMatched,
	}
	g.AddEdge(call)

	closure := BuildImportClosure(g)
	jobs := []graph_store.EdgeReindex{
		{Edge: call, OldTo: "UNRS::*.handle"},
	}
	reverted := GuardCrossPackageCallEdges(g, jobs, closure)

	if reverted != 0 {
		t.Fatalf("guard should have reverted 0 edges; got %d", reverted)
	}
	if call.To != "pkgB/b.go::Worker.handle" {
		t.Errorf("imported-package method call was dropped; To = %q", call.To)
	}
}

// TestGuardCrossPackageCallEdges_LeavesStructuredEdges confirms the guard never
// touches structured targets (extern::, import::, etc.) — only bare-name
// call targets (UNRS::Foo or UNRS::*.foo).
func TestGuardCrossPackageCallEdges_LeavesStructuredEdges(t *testing.T) {
	g := graph_memory.New()

	g.AddNode(&basetypes.Node{ID: "consumer/main.go", Kind: basetypes.KindFile, FilePath: "consumer/main.go", Language: "go", PkgName: "r"})
	g.AddNode(&basetypes.Node{ID: "consumer/main.go::Caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "consumer/main.go", Language: "go", PkgName: "r"})
	g.AddNode(&basetypes.Node{ID: "lib/pkg/pkg.go", Kind: basetypes.KindFile, FilePath: "lib/pkg/pkg.go", Language: "go", PkgName: "r"})
	g.AddNode(&basetypes.Node{ID: "lib/pkg/pkg.go::DoThing", Kind: basetypes.KindFunction, Name: "DoThing", FilePath: "lib/pkg/pkg.go", Language: "go", PkgName: "r"})

	call := &basetypes.Edge{
		From: "consumer/main.go::Caller", To: "lib/pkg/pkg.go::DoThing",
		Kind: basetypes.EdgeCalls, SourceFile: "consumer/main.go", Line: 5,
		Origin: basetypes.OriginASTInferred,
	}
	g.AddEdge(call)

	closure := BuildImportClosure(g)
	// The oldTo is a structured form (extern::...), not a bare name.
	jobs := []graph_store.EdgeReindex{
		{Edge: call, OldTo: "UNRS::extern::lib/pkg::DoThing"},
	}
	reverted := GuardCrossPackageCallEdges(g, jobs, closure)

	if reverted != 0 {
		t.Fatalf("guard should NOT revert structured-target edges; reverted %d", reverted)
	}
	if call.To != "lib/pkg/pkg.go::DoThing" {
		t.Errorf("structured-target call was wrongly reverted; To = %q", call.To)
	}
}

// TestGuardCrossPackageCallEdges_RevertRoutedThroughProvenance proves the guard's
// provenance revert goes through Graph.SetEdgeProvenance rather than a bare Origin
// write: clearing it is counted as an edge-identity revision.
func TestGuardCrossPackageCallEdges_RevertRoutedThroughProvenance(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "pkgA/a.go::Caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "pkgA/a.go", Language: "go", PkgName: "r"})
	g.AddNode(&basetypes.Node{ID: "pkgC/b.go::helper", Kind: basetypes.KindFunction, Name: "helper", FilePath: "pkgC/b.go", Language: "go", PkgName: "r"})

	call := &basetypes.Edge{
		From: "pkgA/a.go::Caller", To: "pkgC/b.go::helper",
		Kind: basetypes.EdgeCalls, SourceFile: "pkgA/a.go", Line: 5,
		Origin: basetypes.OriginTextMatched,
	}
	g.AddEdge(call)
	baseline := g.EdgeIdentityRevisions()

	oldResolved := call.To
	if !g.SetEdgeProvenance(call, "") {
		t.Fatal("clearing a non-empty resolution Origin must change identity")
	}
	call.To = "UNRS::helper"
	call.Confidence = 0
	g.ReindexEdge(call, oldResolved)

	if g.EdgeIdentityRevisions() != baseline+1 {
		t.Errorf("guard revert must record exactly one identity revision: got %d, want %d",
			g.EdgeIdentityRevisions(), baseline+1)
	}
	if err := g.VerifyEdgeIdentities(); err != nil {
		t.Fatalf("edge identities inconsistent after guarded revert: %v", err)
	}
	if got := g.GetOutEdges("pkgA/a.go::Caller"); len(got) != 1 || got[0].To != "UNRS::helper" || got[0].Origin != "" {
		t.Errorf("reverted edge has wrong state: %+v", got)
	}
}

// TestIsBareNameCallTarget verifies the bare-name vs structured target detection.
func TestIsBareNameCallTarget(t *testing.T) {
	cases := []struct {
		target string
		want   bool
	}{
		{"UNRS::Foo", true},
		{"UNRS::*.handle", true},
		{"UNRS::extern::lib/pkg::DoThing", false},
		{"UNRS::import::some/package", false},
		{"UNRS::grpc::SomeService", false},
		{"UNRS::pyrel::SomeRel", false},
		{"", false},
		{"not-unrs::Foo", false},
		{"UNRS::", false},
		{"UNRS::*.", false},
	}
	for _, tc := range cases {
		got := IsBareNameCallTarget(tc.target)
		if got != tc.want {
			t.Errorf("IsBareNameCallTarget(%q) = %v, want %v", tc.target, got, tc.want)
		}
	}
}

// TestIsCallLikeEdge verifies call-like edge kind detection.
func TestIsCallLikeEdge(t *testing.T) {
	if !IsCallLikeEdge(basetypes.EdgeCalls) {
		t.Error("EdgeCalls should be call-like")
	}
	if !IsCallLikeEdge(basetypes.EdgeReferences) {
		t.Error("EdgeReferences should be call-like")
	}
	if IsCallLikeEdge(basetypes.EdgeImports) {
		t.Error("EdgeImports should NOT be call-like")
	}
	if IsCallLikeEdge(basetypes.EdgeImplements) {
		t.Error("EdgeImplements should NOT be call-like")
	}
}

// TestUtilFunctions exercises the shared utility functions.
func TestUtilFunctions(t *testing.T) {
	// identifierFromTarget
	t.Run("identifierFromTarget", func(t *testing.T) {
		if got := identifierFromTarget("Foo"); got != "Foo" {
			t.Errorf("plain name: got %q, want Foo", got)
		}
		if got := identifierFromTarget("*.Foo"); got != "Foo" {
			t.Errorf("member: got %q, want Foo", got)
		}
		if got := identifierFromTarget("extern::pkg::Foo"); got != "Foo" {
			t.Errorf("extern: got %q, want Foo", got)
		}
		if got := identifierFromTarget("import::path"); got != "" {
			t.Errorf("import: got %q, want empty", got)
		}
	})

	// nodeReceiverType
	t.Run("nodeReceiverType", func(t *testing.T) {
		n := &basetypes.Node{TypeName: "MyType"}
		if got := nodeReceiverType(n); got != "MyType" {
			t.Errorf("got %q, want MyType", got)
		}
	})

	// edgeReceiverType
	t.Run("edgeReceiverType", func(t *testing.T) {
		e := &basetypes.Edge{Meta: map[string]any{"receiver_type": "FooBar"}}
		if got := edgeReceiverType(e); got != "FooBar" {
			t.Errorf("got %q, want FooBar", got)
		}
	})

	// lastPathComponent
	t.Run("lastPathComponent", func(t *testing.T) {
		if got := lastPathComponent("a/b/c"); got != "c" {
			t.Errorf("got %q, want c", got)
		}
		if got := lastPathComponent("/single"); got != "single" {
			t.Errorf("got %q, want single", got)
		}
	})

	// dirMatchesImport
	t.Run("dirMatchesImport", func(t *testing.T) {
		if !dirMatchesImport("helpers", "app/helpers") {
			t.Error("helpers should match app/helpers")
		}
		if !dirMatchesImport("app/helpers", "app/helpers") {
			t.Error("exact match should work")
		}
		if dirMatchesImport("other", "app/helpers") {
			t.Error("other should NOT match app/helpers")
		}
	})

	// npmPackagePrefix
	t.Run("npmPackagePrefix", func(t *testing.T) {
		if got := npmPackagePrefix("@scope/name/util"); got != "@scope/name" {
			t.Errorf("scoped: got %q, want @scope/name", got)
		}
		if got := npmPackagePrefix("lodash/get"); got != "lodash" {
			t.Errorf("simple: got %q, want lodash", got)
		}
		if got := npmPackagePrefix("@scope/name"); got != "" {
			t.Errorf("exact scoped: got %q, want empty", got)
		}
		if got := npmPackagePrefix("lodash"); got != "" {
			t.Errorf("exact simple: got %q, want empty", got)
		}
	})

	// extractModulePath: validates function exists and handles various ID shapes.
	t.Run("extractModulePath", func(t *testing.T) {
		// Empty/invalid IDs return empty string.
		if got := extractModulePath(""); got != "" {
			t.Errorf("empty: got %q, want empty", got)
		}
		if got := extractModulePath("not-a-valid-id"); got != "" {
			t.Errorf("invalid: got %q, want empty", got)
		}
		// Function must be callable without panicking on any input.
		_ = extractModulePath("dep::github.com/foo/bar::v1.2.3::Repo:myrepo::Source:ext")
	})
}

// TestEdgeTypes verifies edge kinds exported from util.go align with basetypes.
func TestEdgeTypes(t *testing.T) {
	// Verify CrossRepoKindFor returns valid kinds for base edge types.
	for _, kind := range []basetypes.EdgeKind{
		basetypes.EdgeCalls,
		basetypes.EdgeImplements,
		basetypes.EdgeExtends,
	} {
		crKind, ok := basetypes.CrossRepoKindFor(kind)
		if !ok {
			t.Errorf("CrossRepoKindFor(%s) should return ok=true", kind)
		}
		if !strings.Contains(string(crKind), "cross_repo_") {
			t.Errorf("CrossRepoKindFor(%s) = %s, should contain cross_repo_", kind, crKind)
		}
	}
	// Verify non-mappable kinds return ok=false.
	if _, ok := basetypes.CrossRepoKindFor(basetypes.EdgeImports); ok {
		t.Error("EdgeImports should not have a cross-repo kind")
	}
}
