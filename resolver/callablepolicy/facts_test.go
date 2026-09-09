package callablepolicy

import (
	"strings"
	"testing"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/languages/langutils/callable"
)

func normalizeAccessTestNode(node *basetypes.Node) {
	boundaries := callable.AccessBoundaries(node)
	for index := range boundaries {
		switch boundaries[index].Scope {
		case basetypes.AccessScopeFile:
			boundaries[index].Identity = strings.ReplaceAll(node.FilePath, `\`, "/")
		case basetypes.AccessScopePackage:
			boundaries[index].Identity = Package(node)
		case basetypes.AccessScopeModule:
			boundaries[index].Identity = Module(node)
		case basetypes.AccessScopeProject, basetypes.AccessScopeCompilationModule, basetypes.AccessScopeAssembly, basetypes.AccessScopeCrate, basetypes.AccessScopeDirectorySubtree:
			boundaries[index].Identity = InternalUnit(node)
		}
	}
	callable.SetAccessBoundaries(node, boundaries)
	node.AccessBoundaryState = basetypes.AccessBoundaryStateComplete
}

// TestFactsFromNodeNormalizesLanguageBoundaries verifies declaration fact adaptation.
func TestFactsFromNodeNormalizesLanguageBoundaries(t *testing.T) {
	tests := []struct {
		name, language, visibility, owner string
		scope                             basetypes.AccessBoundaryScope
		exported                          any
	}{
		{name: "go package private", language: basetypes.LanguageGo, visibility: basetypes.VisibilityPrivate, scope: basetypes.AccessScopePackage},
		{name: "c file private", language: basetypes.LanguageC, visibility: basetypes.VisibilityPrivate, scope: basetypes.AccessScopeFile},
		{name: "cpp file private", language: basetypes.LanguageCpp, visibility: basetypes.VisibilityPrivate, scope: basetypes.AccessScopeFile},
		{name: "kotlin file private", language: basetypes.LanguageKotlin, visibility: basetypes.VisibilityPrivate, scope: basetypes.AccessScopeFile},
		{name: "internal assembly", language: basetypes.LanguageCSharp, visibility: basetypes.VisibilityInternal, scope: basetypes.AccessScopeAssembly},
		{name: "package visibility", language: basetypes.LanguageJava, visibility: basetypes.VisibilityPackage, scope: basetypes.AccessScopePackage},
		{name: "typescript unexported", language: basetypes.LanguageTypeScript, visibility: basetypes.VisibilityPublic, exported: false, scope: basetypes.AccessScopeModule},
		{name: "owned private", language: basetypes.LanguageCSharp, visibility: basetypes.VisibilityPrivate, owner: "Service"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			meta := map[string]any{basetypes.MetaVisibility: test.visibility}
			if test.exported != nil {
				meta[basetypes.MetaIsExported] = test.exported
			}
			node := &basetypes.Node{Language: test.language, TypeName: test.owner, FilePath: `src\service.ext`, UnitID: "unit", ProjectID: "project", WorkspaceID: "workspace", RepoPrefix: "repo", Meta: meta}
			appendDeclarationBoundary(node, test.scope)
			normalizeAccessTestNode(node)
			facts := FactsFromNode(node, nil)
			if test.scope == "" {
				if facts.Visibility != test.visibility || len(facts.AccessBoundaries) != 0 {
					t.Fatalf("FactsFromNode() = %#v", facts)
				}
				return
			}
			if facts.Visibility != basetypes.VisibilityPublic || len(facts.AccessBoundaries) != 1 || facts.AccessBoundaries[0].Scope != test.scope {
				t.Fatalf("FactsFromNode() = %#v, want public/%s", facts, test.scope)
			}
		})
	}
}

func TestFactsFromNodeDoesNotInferBuildIdentityFromNamespace(t *testing.T) {
	node := &basetypes.Node{
		Language: basetypes.LanguageCSharp, UnitID: "namespace-unit", UnitKind: basetypes.CodeUnitKindNamespace,
		Meta: map[string]any{basetypes.MetaVisibility: basetypes.VisibilityInternal},
	}
	facts := FactsFromNode(node, nil)
	if facts.Assembly != "" {
		t.Fatalf("assembly identity = %q, want empty without build metadata", facts.Assembly)
	}
	node.Meta[basetypes.MetaAssemblyID] = "workspace::repo::project::assembly::service"
	node.Meta[basetypes.MetaCompilationID] = "workspace::repo::project::compilation::main"
	facts = FactsFromNode(node, nil)
	if facts.Assembly == "" || facts.CompilationModule == "" {
		t.Fatalf("explicit build identities were not consumed: %#v", facts)
	}
}

// TestFactsFromNodeTreatsGoMethodsAsPackagePrivate verifies Go receiver methods use package access.
func TestFactsFromNodeTreatsGoMethodsAsPackagePrivate(t *testing.T) {
	node := &basetypes.Node{Language: basetypes.LanguageGo, TypeName: "service", UnitID: "package", Meta: map[string]any{basetypes.MetaVisibility: basetypes.VisibilityPrivate}}
	appendDeclarationBoundary(node, basetypes.AccessScopePackage)
	normalizeAccessTestNode(node)
	facts := FactsFromNode(node, nil)
	if facts.Visibility != basetypes.VisibilityPublic || len(facts.AccessBoundaries) != 1 || facts.AccessBoundaries[0].Scope != basetypes.AccessScopePackage {
		t.Fatalf("FactsFromNode() = %#v", facts)
	}
}

// TestFactsFromNodeComposesGoPackageAndInternalBoundaries verifies independent declaration and container constraints.
func TestFactsFromNodeComposesGoPackageAndInternalBoundaries(t *testing.T) {
	node := &basetypes.Node{Language: basetypes.LanguageGo, Kind: basetypes.KindFunction, UnitID: "service", ProjectID: "project", FilePath: "app/internal/service/run.go", Meta: map[string]any{
		basetypes.MetaVisibility: basetypes.VisibilityPrivate,
	}}
	appendDeclarationBoundary(node, basetypes.AccessScopePackage)
	normalizeAccessTestNode(node)
	callable.AppendAccessBoundary(node, basetypes.AccessBoundaryFact{Scope: basetypes.AccessScopeDirectorySubtree, Root: "app", Identity: "project", Origin: basetypes.AccessBoundaryOriginContainer})
	facts := FactsFromNode(node, nil)
	if facts.Visibility != basetypes.VisibilityPublic || len(facts.AccessBoundaries) != 2 ||
		facts.AccessBoundaries[0].Scope != basetypes.AccessScopePackage || facts.AccessBoundaries[1].Scope != basetypes.AccessScopeDirectorySubtree {
		t.Fatalf("FactsFromNode() = %#v", facts)
	}
	insideOtherPackage := CallContext{CallerPackage: "client", CallerProject: "project", CallerFile: "app/client/main.go"}
	if got := Evaluate(insideOtherPackage, facts).Compatibility; got != Rejected {
		t.Fatalf("cross-package internal access = %v, want rejected", got)
	}
}

// appendDeclarationBoundary adds an explicit parser fact to a Resolver fixture.
func appendDeclarationBoundary(node *basetypes.Node, scope basetypes.AccessBoundaryScope) {
	if node == nil || scope == "" {
		return
	}
	callable.AppendAccessBoundary(node, basetypes.AccessBoundaryFact{Scope: scope, Origin: basetypes.AccessBoundaryOriginDeclaration})
}

// TestMergeReasons verifies stable de-duplication across memory and JSON values.
func TestMergeReasons(t *testing.T) {
	got := MergeReasons([]string{"a", "b"}, []any{"b", "c", 1}, nil)
	if len(got) != 3 || got[0] != "a" || got[1] != "b" || got[2] != "c" {
		t.Fatalf("MergeReasons() = %#v", got)
	}
}

// TestMetadataCount verifies persisted numeric representations.
func TestMetadataCount(t *testing.T) {
	if MetadataCount(1) != 1 || MetadataCount(int64(2)) != 2 || MetadataCount(float64(3)) != 3 || MetadataCount("4") != 0 {
		t.Fatal("MetadataCount returned an unexpected value")
	}
}

// TestFactsFromNodePreservesExplicitFacts verifies metadata decoding and inference.
func TestFactsFromNodePreservesExplicitFacts(t *testing.T) {
	owner := &basetypes.Node{Meta: map[string]any{basetypes.MetaFriendOwners: []any{"Friend", 7}}}
	node := &basetypes.Node{
		Kind: basetypes.KindMethod, Language: basetypes.LanguageJava, TypeName: "Service", UnitID: "unit", FilePath: "src/service.java",
		Meta: map[string]any{basetypes.MetaVisibility: basetypes.VisibilityPublic, basetypes.MetaIsStatic: true,
			basetypes.MetaIsExported: true},
	}
	callable.AppendAccessBoundary(node, basetypes.AccessBoundaryFact{Scope: basetypes.AccessScopeDirectorySubtree, Root: `src\internal`, Identity: "project", Origin: basetypes.AccessBoundaryOriginContainer})
	facts := FactsFromNode(node, owner)
	if facts.Owner != "unit::::Service" || !facts.Static.Known || !facts.Static.Value || !facts.Constructor.Known || facts.Constructor.Value || !facts.ExplicitExport.Known {
		t.Fatalf("FactsFromNode() = %#v", facts)
	}
	if len(facts.AccessBoundaries) != 1 || facts.AccessBoundaries[0].Root != "src/internal" || len(facts.FriendOwners) != 1 || facts.FriendOwners[0] != "Friend" {
		t.Fatalf("FactsFromNode() boundaries = %#v friends = %#v", facts.AccessBoundaries, facts.FriendOwners)
	}
}

// TestContextFromNodesAndCacheKey verifies callsite adaptation and cache isolation.
func TestContextFromNodesAndCacheKey(t *testing.T) {
	caller := &basetypes.Node{TypeName: "Caller", UnitID: "client", FilePath: `src\caller.go`}
	candidate := &basetypes.Node{Language: basetypes.LanguageGo, UnitID: "service", FilePath: "service/run.go", Meta: map[string]any{basetypes.MetaVisibility: basetypes.VisibilityPublic}}
	edge := &basetypes.Edge{Meta: map[string]any{basetypes.MetaIsStaticAccess: true, basetypes.MetaIsConstructor: false}}
	subtype := OptionalBool{Known: true, Value: true}
	context := ContextFromNodes(edge, caller, basetypes.LanguageGo, subtype)
	if context.CallerOwner != "client::::Caller" || context.CallerFile != "src/caller.go" || !context.StaticDispatch.Known || !context.StaticDispatch.Value || context.Constructor.Value || context.CallerSubtype != subtype {
		t.Fatalf("ContextFromNodes() = %#v", context)
	}
	first := CacheKey(edge, caller, candidate, basetypes.LanguageGo, subtype)
	second := CacheKey(edge, caller, candidate, basetypes.LanguageGo, OptionalBool{})
	if first == second {
		t.Fatalf("CacheKey() did not isolate subtype facts: %q", first)
	}
}

// TestIdentityFallbacks verifies package, module, owner, and project identities.
func TestIdentityFallbacks(t *testing.T) {
	goNode := &basetypes.Node{Language: basetypes.LanguageGo, FilePath: "src/pkg/file.go", WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "project"}
	if Package(goNode) != "workspace::repo::src/pkg" || InternalUnit(goNode) != "workspace::repo::project" || Module(goNode) != "workspace::repo::project" {
		t.Fatalf("Go identities = %q %q %q", Package(goNode), InternalUnit(goNode), Module(goNode))
	}
	metaOwner := &basetypes.Node{ScopeID: "scope", PkgName: "pkg", Meta: map[string]any{basetypes.MetaReceiver: " Receiver "}}
	if Owner(metaOwner) != "Receiver" || Package(metaOwner) != "::::pkg" || InternalUnit(metaOwner) != "scope" || Module(metaOwner) != "scope" {
		t.Fatalf("fallback identities = %q %q %q %q", Owner(metaOwner), Package(metaOwner), InternalUnit(metaOwner), Module(metaOwner))
	}
	if Owner(nil) != "" || Package(nil) != "" || InternalUnit(nil) != "" || Module(nil) != "" {
		t.Fatal("nil identities must be empty")
	}
}

// TestMergeDecisions verifies container-chain precedence.
func TestMergeDecisions(t *testing.T) {
	rejected := Decision{Compatibility: Rejected, Reason: "left"}
	compatible := Decision{Compatibility: Compatible}
	unknown := Decision{Compatibility: Indeterminate, Reason: "unknown"}
	if got := MergeDecisions(rejected, compatible); got != rejected {
		t.Fatalf("left rejection = %#v", got)
	}
	if got := MergeDecisions(compatible, rejected); got != rejected {
		t.Fatalf("right rejection = %#v", got)
	}
	if got := MergeDecisions(unknown, compatible); got != unknown {
		t.Fatalf("indeterminate precedence = %#v", got)
	}
}
