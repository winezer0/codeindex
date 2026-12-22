package graph_sqlite_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

type fullDispatchInputs struct{ *graph_sqlite.Store }

// TestCompactDispatchKeepsConsumedFactsAndFullEvidence checks projection-only pruning in each language mode.
func TestCompactDispatchKeepsConsumedFactsAndFullEvidence(t *testing.T) {
	for _, language := range []string{basetypes.LanguageJava, basetypes.LanguageGo, ""} {
		t.Run("method-language="+language, func(t *testing.T) {
			db, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "dispatch.sqlite"))
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, db.Close()) })
			scopeID, err := scope.BuildScopeID("test", "repo", ".")
			require.NoError(t, err)
			require.NoError(t, db.SetRepoIndexStateContext(t.Context(), graph_store.RepoIndexState{ScopeID: scopeID, WorkspaceID: "test", RepoPrefix: "repo", ProjectID: ".", AnalysisContractSnapshot: analysiscontract.ContractSnapshot()}))
			method := &basetypes.Node{Kind: basetypes.KindMethod, Name: "run", TypeName: "Worker", Language: language, ArgCount: basetypes.ArityPtr(basetypes.ExactArity(1))}
			parameter := &basetypes.Node{Kind: basetypes.KindParam, Name: "input", Meta: map[string]any{basetypes.MetaPosition: 1, basetypes.MetaType: "String"}}
			for _, node := range []*basetypes.Node{method, parameter} {
				node.ScopeID, node.WorkspaceID, node.RepoPrefix, node.ProjectID = scopeID, "test", "repo", "."
				node.PkgName, node.FilePath, node.StartLine, node.StartCol, node.EndLine, node.EndCol = "sample", "main.source", 2, 3, 4, 5
				node.InitNodeID()
			}
			require.NoError(t, db.AddBatchContext(t.Context(), []*basetypes.Node{method, parameter}, []*basetypes.Edge{{From: parameter.ID, To: method.ID, Kind: basetypes.EdgeParamOf}}))
			before, err := db.AllNodesContext(t.Context())
			require.NoError(t, err)
			nodes, edges, err := db.MethodDispatchInputsContext(t.Context())
			require.NoError(t, err)
			want := make(map[string]*basetypes.Node)
			for _, node := range before {
				projected := &basetypes.Node{ID: node.ID, Kind: node.Kind, Name: node.Name, Language: node.Language, RepoPrefix: node.RepoPrefix, PkgName: node.PkgName, WorkspaceID: node.WorkspaceID, ProjectID: node.ProjectID, ScopeID: node.ScopeID, TypeName: node.TypeName, ArgCount: node.ArgCount}
				if language == basetypes.LanguageJava && node.Kind == basetypes.KindParam {
					projected.Meta = node.Meta
				}
				want[node.ID] = projected
			}
			got := make(map[string]*basetypes.Node)
			for _, node := range nodes {
				got[node.ID] = node
			}
			require.Equal(t, want, got)
			require.Equal(t, []*basetypes.Edge{{From: parameter.ID, To: method.ID, Kind: basetypes.EdgeParamOf}}, edges)
			after, err := db.AllNodesContext(t.Context())
			require.NoError(t, err)
			require.Equal(t, before, after)
			require.NotEmpty(t, after[0].FilePath)
		})
	}
}

// MethodDispatchInputsContext reconstructs the original complete-row projection inputs for comparison.
func (reader fullDispatchInputs) MethodDispatchInputsContext(ctx context.Context) ([]*basetypes.Node, []*basetypes.Edge, error) {
	nodes, edges, err := reader.ProjectionInputsContext(ctx)
	if err != nil {
		return nil, nil, err
	}
	var selectedNodes []*basetypes.Node
	var selectedEdges []*basetypes.Edge
	for _, node := range nodes {
		switch node.Kind {
		case basetypes.KindMethod, basetypes.KindType, basetypes.KindInterface, basetypes.KindParam, basetypes.KindGenericParam:
			selectedNodes = append(selectedNodes, node)
		}
	}
	for _, edge := range edges {
		switch edge.Kind {
		case basetypes.EdgeMemberOf, basetypes.EdgeImplements, basetypes.EdgeExtends, basetypes.EdgeParamOf:
			selectedEdges = append(selectedEdges, edge)
		}
	}
	return selectedNodes, selectedEdges, nil
}

// TestCompactDispatchMatchesFullJavaProjection retains overloads, parameter types and complete path evidence.
func TestCompactDispatchMatchesFullJavaProjection(t *testing.T) {
	for _, language := range []string{basetypes.LanguageJava, "", basetypes.LanguageGo} {
		t.Run("parameter-language="+language, func(t *testing.T) {
			testCompactJavaDispatchProjection(t, language)
		})
	}
}

// testCompactJavaDispatchProjection compares complete query results for explicitly bound parameter languages.
func testCompactJavaDispatchProjection(t *testing.T, parameterLanguage string) {
	db, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "dispatch.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	scopeID, err := scope.BuildScopeID("test", "repo", ".")
	require.NoError(t, err)
	require.NoError(t, db.SetRepoIndexStateContext(t.Context(), graph_store.RepoIndexState{ScopeID: scopeID, WorkspaceID: "test", RepoPrefix: "repo", ProjectID: ".", AnalysisContractSnapshot: analysiscontract.ContractSnapshot()}))
	parent := &basetypes.Node{Kind: basetypes.KindInterface, Name: "Runner"}
	child := &basetypes.Node{Kind: basetypes.KindType, Name: "Worker"}
	caller := &basetypes.Node{Kind: basetypes.KindFunction, Name: "entry"}
	method := func(owner, name string) *basetypes.Node {
		arity, parseErr := basetypes.ParseArityRange("1")
		require.NoError(t, parseErr)
		return &basetypes.Node{Kind: basetypes.KindMethod, Name: "run", QualName: name, TypeName: owner, ArgCount: &arity}
	}
	abstract, exact, overload := method("Runner", "Runner.run"), method("Worker", "Worker.runInt"), method("Worker", "Worker.runString")
	parameter := func(name, typeName string) *basetypes.Node {
		return &basetypes.Node{Kind: basetypes.KindParam, Name: name, Meta: map[string]any{basetypes.MetaPosition: 1, basetypes.MetaType: typeName, basetypes.MetaVariadic: false}}
	}
	parentParam, exactParam, otherParam := parameter("parentArg", "int"), parameter("exactArg", "int"), parameter("otherArg", "String")
	nodes := []*basetypes.Node{parent, child, caller, abstract, exact, overload, parentParam, exactParam, otherParam}
	for index, node := range nodes {
		node.Language, node.FilePath, node.StartLine, node.EndLine = basetypes.LanguageJava, "Main.java", index+1, index+1
		node.ScopeID, node.WorkspaceID, node.RepoPrefix, node.ProjectID = scopeID, "test", "repo", "."
		node.InitNodeID()
	}
	// Signature applicability belongs to the Java method, including parameters
	// whose own language is absent or differs in the persisted facts.
	for _, node := range []*basetypes.Node{parentParam, exactParam, otherParam} {
		node.Language = parameterLanguage
		node.InitNodeID()
	}
	edge := func(from, to *basetypes.Node, kind basetypes.EdgeKind) *basetypes.Edge {
		return &basetypes.Edge{From: from.ID, To: to.ID, Kind: kind, Origin: basetypes.OriginASTResolved, Meta: map[string]any{"preserved_evidence": "original"}}
	}
	require.NoError(t, db.AddBatchContext(t.Context(), nodes, []*basetypes.Edge{
		edge(caller, abstract, basetypes.EdgeCalls), edge(child, parent, basetypes.EdgeImplements),
		edge(abstract, parent, basetypes.EdgeMemberOf), edge(exact, child, basetypes.EdgeMemberOf), edge(overload, child, basetypes.EdgeMemberOf),
		edge(parentParam, abstract, basetypes.EdgeParamOf), edge(exactParam, exact, basetypes.EdgeParamOf), edge(otherParam, overload, basetypes.EdgeParamOf),
	}))
	compact, err := queryserv.NewService(db)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, compact.CloseSourceOperations()) })
	full, err := queryserv.NewService(fullDispatchInputs{db})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, full.CloseSourceOperations()) })
	request := toolscontract.FlowPathRequest{SourceIDs: []string{caller.ID}, TargetIDs: []string{exact.ID, overload.ID}, FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall, MaxDepth: 3, Limit: 8, IncludeEvidenceEdges: true}}
	want, err := full.QueryFlowPaths(t.Context(), request)
	require.NoError(t, err)
	got, err := compact.QueryFlowPaths(t.Context(), request)
	require.NoError(t, err)
	wantJSON, err := json.Marshal(want)
	require.NoError(t, err)
	gotJSON, err := json.Marshal(got)
	require.NoError(t, err)
	require.Equal(t, string(wantJSON), string(gotJSON))
	require.Len(t, got.Paths, 1)
	require.Equal(t, []string{caller.ID, abstract.ID, exact.ID}, got.Paths[0].NodeIDs)
	require.Equal(t, "original", got.Paths[0].Edges[0].Meta["preserved_evidence"])
}
