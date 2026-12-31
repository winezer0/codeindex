package calltarget

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

func TestApplyImportBinding(t *testing.T) {
	g := graph_memory.New()
	scopeID, err := scope.BuildScopeID("workspace", "repo", "project")
	if err != nil {
		t.Fatal(err)
	}
	caller := canonicalScopedNode(&basetypes.Node{ID: "caller", FilePath: "main.go", RepoPrefix: "repo", WorkspaceID: "workspace", ProjectID: "project", ScopeID: scopeID})
	g.AddNodeContext(context.Background(), caller)
	err = g.ReplaceImportBindingsInScopeContext(context.Background(), scope.CodeScope{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "project", ScopeID: scopeID}, "main.go", []graph_store.ImportBinding{{BindingKind: basetypes.ImportBindingKindNamed, Language: basetypes.LanguageGo, RepoPrefix: "repo", ProjectID: "project", ScopeID: scopeID, FilePath: "main.go", LocalName: "anyignore", ImportedName: "anyignore", ImportPath: "github.com/winezer0/go-gitignore", ResolutionSource: basetypes.ImportBindingSourceParserHeuristic, ImportSiteID: "main-import"}})
	if err != nil {
		t.Fatal(err)
	}
	r := New(g)
	resolverCtx := mustBuildResolverContext(t, context.Background(), g)
	target := basetypes.ToNode{PkgName: "anyignore", Name: "Func"}
	if err := r.applyImportBinding(resolverCtx, &basetypes.Edge{From: caller.ID}, &target); err != nil {
		t.Fatal(err)
	}
	if target.PkgName != "github.com/winezer0/go-gitignore" {
		t.Fatalf("pkg_name = %q", target.PkgName)
	}
}
func TestApplyImportBindingQualifiesReceiverType(t *testing.T) {
	g := graph_memory.New()
	scopeID, err := scope.BuildScopeID("workspace", "repo", "project")
	require.NoError(t, err)
	caller := canonicalScopedNode(&basetypes.Node{ID: "caller", FilePath: "main.java", ScopeID: scopeID, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "project"})
	require.NoError(t, g.AddBatchContext(context.Background(), []*basetypes.Node{caller}, nil))
	require.NoError(t, g.ReplaceImportBindingsInScopeContext(context.Background(), scope.CodeScope{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "project", ScopeID: scopeID}, "main.java", []graph_store.ImportBinding{{BindingKind: basetypes.ImportBindingKindNamed,
		WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "project", ScopeID: scopeID,
		FilePath: "main.java", Language: basetypes.LanguageJava, ImportPath: "alpha/Service", LocalName: "Service", ImportedName: "Service", ResolutionSource: basetypes.ImportBindingSourceParserHeuristic, ImportSiteID: "service-import",
	}}))
	edge := &basetypes.Edge{From: caller.ID, Meta: map[string]any{basetypes.MetaReceiverType: "Service"}}
	target := &basetypes.ToNode{PkgName: "Service"}
	r := New(g)
	ctx := mustBuildResolverContext(t, context.Background(), g)
	require.NoError(t, r.applyImportBinding(ctx, edge, target))
	require.Equal(t, "alpha/Service", target.PkgName)
	require.Equal(t, "alpha.Service", edge.Meta[basetypes.MetaReceiverType])
}
func TestApplyImportBindingPreservesReceiverTypeForRelativeModule(t *testing.T) {
	edge := &basetypes.Edge{Meta: map[string]any{basetypes.MetaReceiverType: "UserService"}}
	applyReceiverImportBinding(edge, "UserService", "./service")
	if got := edge.Meta[basetypes.MetaReceiverType]; got != "UserService" {
		t.Fatalf("receiver type = %#v, want UserService", got)
	}
}

func TestApplyReceiverImportBindingPreservesPythonTypeIdentity(t *testing.T) {
	edge := &basetypes.Edge{
		To:   basetypes.ToNode{Language: basetypes.LanguagePython, NodeKind: basetypes.KindMethod, Name: "save"}.InitToNodeID(),
		Meta: map[string]any{basetypes.MetaReceiverType: "UserRepository"},
	}
	applyReceiverImportBinding(edge, "UserRepository", "repository")
	require.Equal(t, "UserRepository", edge.Meta[basetypes.MetaReceiverType])
}

func TestImportBindingAliasesUsesExplicitLocalAliasEvidence(t *testing.T) {
	target := &basetypes.ToNode{PkgName: "WorkerAlias"}
	for _, tc := range []struct {
		name string
		meta map[string]any
		want []string
	}{
		{name: "explicit alias", meta: map[string]any{basetypes.MetaImportLocalName: "WorkerAlias", basetypes.MetaReceiverType: "Worker"}, want: []string{"WorkerAlias"}},
		{name: "explicitly out of scope", meta: map[string]any{basetypes.MetaImportLocalName: "", basetypes.MetaReceiverType: "WorkerAlias"}, want: nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := importBindingAliases(&basetypes.Edge{Meta: tc.meta}, target)
			if len(got) != len(tc.want) {
				t.Fatalf("aliases=%v, want %v", got, tc.want)
			}
			for index := range got {
				if got[index] != tc.want[index] {
					t.Fatalf("aliases=%v, want %v", got, tc.want)
				}
			}
		})
	}
}
func TestApplyImportBindingUsesReceiverAliasWhenTargetPackageIsIncomplete(t *testing.T) {
	for _, targetPackage := range []string{"", "*"} {
		t.Run("target_package="+targetPackage, func(t *testing.T) {
			g := graph_memory.New()
			scopeID, err := scope.BuildScopeID("workspace", "repo", "project")
			require.NoError(t, err)
			caller := canonicalScopedNode(&basetypes.Node{ID: "caller-" + targetPackage, FilePath: "main.java", ScopeID: scopeID, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "project"})
			require.NoError(t, g.AddBatchContext(context.Background(), []*basetypes.Node{caller}, nil))
			require.NoError(t, g.ReplaceImportBindingsInScopeContext(context.Background(), scope.CodeScope{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "project", ScopeID: scopeID}, "main.java", []graph_store.ImportBinding{{BindingKind: basetypes.ImportBindingKindNamed,
				WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "project", ScopeID: scopeID,
				FilePath: "main.java", Language: basetypes.LanguageJava, ImportPath: "alpha/Service", LocalName: "Service", ImportedName: "Service", ResolutionSource: basetypes.ImportBindingSourceParserHeuristic, ImportSiteID: "service-import",
			}}))
			r := New(g)
			ctx := mustBuildResolverContext(t, context.Background(), g)
			edge := &basetypes.Edge{Meta: map[string]any{
				basetypes.MetaReceiverType: "Service",
			}}
			edge.From = caller.ID
			target := &basetypes.ToNode{PkgName: targetPackage}
			require.NoError(t, r.applyImportBinding(ctx, edge, target))
			require.Equal(t, "alpha/Service", target.PkgName)
			require.Equal(t, "alpha.Service", edge.Meta[basetypes.MetaReceiverType])
		})
	}
}
