package syntheticresolve

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/resolver/catalogcandidate"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/stdlib"
)

// TestCandidatesConstructScopedExternalNodes verifies function and method materialization.
func TestCandidatesConstructScopedExternalNodes(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	scopeID, err := scope.BuildScopeID("workspace", "repo", "project")
	if err != nil {
		t.Fatal(err)
	}
	scopeValue := scope.CodeScope{ScopeID: scopeID, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "project"}
	if err := graph.RegisterScopeContext(ctx, scopeValue); err != nil {
		t.Fatal(err)
	}
	fallback := &basetypes.Node{ScopeID: scopeValue.ScopeID, WorkspaceID: scopeValue.WorkspaceID, RepoPrefix: scopeValue.RepoPrefix, ProjectID: scopeValue.ProjectID}
	zero := basetypes.ExactArity(0)
	function, err := FunctionCandidate(ctx, graph, fallback, stdlib.Function{Language: basetypes.LanguageGo, PackagePath: "os", Name: "Getpid", Kind: basetypes.KindFunction, ArgCount: &zero})
	if err != nil || function == nil || function.ScopeID != scopeID || function.Meta[basetypes.MetaCandidate] != true {
		t.Fatalf("FunctionCandidate() = (%#v, %v)", function, err)
	}
	method, err := MethodCandidate(ctx, graph, fallback, catalogcandidate.Method{Language: basetypes.LanguageGo, PackagePath: "net/url", ReceiverType: "URL", Name: "Query", ArgCount: &zero, ParamTypes: []string{"string"}, ModuleClass: basetypes.ModuleStandardLibrary})
	if err != nil || method == nil || method.TypeName != "URL" || method.Meta[basetypes.MetaSignature] != "Query(string)" {
		t.Fatalf("MethodCandidate() = (%#v, %v)", method, err)
	}
}

// TestCandidatesRejectIncompleteInput verifies public validation branches.
func TestCandidatesRejectIncompleteInput(t *testing.T) {
	if node, err := FunctionCandidate(nil, nil, nil, stdlib.Function{}); node != nil || err != nil {
		t.Fatalf("FunctionCandidate(invalid) = (%#v, %v)", node, err)
	}
	if node, err := MethodCandidate(nil, nil, nil, catalogcandidate.Method{}); node != nil || err != nil {
		t.Fatalf("MethodCandidate(invalid) = (%#v, %v)", node, err)
	}
	if CandidateMeta()[basetypes.MetaSynthetic] != true {
		t.Fatal("CandidateMeta() must mark synthetic nodes")
	}
}
