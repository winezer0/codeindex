package dataflow

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

type candidateCallFixture struct {
	graph                                      *graph_memory.Graph
	caller, closure, parameter, source, result *basetypes.Node
	call, argument, returns                    *basetypes.Edge
}

// newCandidateCallFixture builds native facts with one exact source occurrence.
func newCandidateCallFixture(t *testing.T, change func(*candidateCallFixture)) candidateCallFixture {
	t.Helper()
	scopeID, err := scope.BuildScopeID("test", "app", ".")
	require.NoError(t, err)
	makeNode := func(name string, kind basetypes.NodeKind) *basetypes.Node {
		node := &basetypes.Node{Name: name, Kind: kind, Language: basetypes.LanguagePython, ScopeID: scopeID, WorkspaceID: "test", RepoPrefix: "app", ProjectID: ".", UnitID: "app", FilePath: "call.py", StartLine: 1, StartCol: 1}
		node.InitNodeID()
		return node
	}
	f := candidateCallFixture{graph: graph_memory.New(), caller: makeNode("invoke", basetypes.KindFunction), closure: makeNode("literal", basetypes.KindClosure),
		parameter: makeNode("value", basetypes.KindParam), source: makeNode("input", basetypes.KindParam), result: makeNode("output", basetypes.KindLocal)}
	f.parameter.Meta = map[string]any{basetypes.MetaPosition: 1}
	unknown := basetypes.ToNode{Name: "callback", NodeKind: basetypes.KindFunction, Language: basetypes.LanguagePython, ScopeID: scopeID}
	f.call = &basetypes.Edge{From: f.caller.ID, Kind: basetypes.EdgeCalls, SourceFile: "call.py", Line: 9, SourceCol: 4, Origin: basetypes.OriginASTInferred,
		Meta: map[string]any{basetypes.MetaCallableParameterCandidate: true, basetypes.MetaCallSiteID: "site", basetypes.MetaOccurrenceID: "occurrence",
			basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{{CandidateID: f.closure.ID, Supports: []basetypes.CandidateSupport{{Origin: basetypes.OriginASTInferred, MatchType: "name", ResolutionEvidence: basetypes.EvidenceLexicalScope, Reason: basetypes.ResolverReasonUnresolvedTarget}}}}}}
	f.call.SetTarget(unknown)
	f.argument = &basetypes.Edge{From: f.source.ID, Kind: basetypes.EdgeArgOf, SourceFile: "call.py", Line: 9, SourceCol: 4,
		Meta: map[string]any{basetypes.MetaArgIndex: 1, basetypes.MetaCallerCallable: f.caller.ID, basetypes.MetaCallSiteID: "site", basetypes.MetaOccurrenceID: "occurrence"}}
	f.argument.SetTarget(unknown)
	f.returns = graph_store.CloneEdge(f.argument)
	f.returns.From, f.returns.Kind = f.caller.ID, basetypes.EdgeReturnsTo
	f.returns.SetTargetID(f.result.ID)
	if change != nil {
		change(&f)
	}
	require.NoError(t, f.graph.AddBatchContext(t.Context(), []*basetypes.Node{f.caller, f.closure, f.parameter, f.source, f.result},
		[]*basetypes.Edge{f.call, f.argument, f.returns, {From: f.parameter.ID, To: f.closure.ID, Kind: basetypes.EdgeParamOf}}))
	return f
}

// TestProjectCandidateCall checks slots, occurrence isolation, uncertainty, and detached projection evidence.
func TestProjectCandidateCall(t *testing.T) {
	for _, tc := range []struct {
		name               string
		change             func(*candidateCallFixture)
		arguments, returns int
	}{
		{"native facts", nil, 1, 1},
		{"keyword", func(f *candidateCallFixture) {
			f.argument.Meta[basetypes.MetaArgIndex] = 0
			f.argument.Meta[basetypes.MetaArgumentName] = "value"
			f.parameter.Meta[basetypes.MetaParameterKind] = basetypes.ParameterKeywordOnly
		}, 1, 1},
		{"missing slot", func(f *candidateCallFixture) { delete(f.argument.Meta, basetypes.MetaArgIndex) }, 0, 1},
		{"wrong slot", func(f *candidateCallFixture) { f.argument.Meta[basetypes.MetaArgIndex] = 2 }, 0, 1},
		{"other occurrence", func(f *candidateCallFixture) { f.argument.Meta[basetypes.MetaOccurrenceID] = "other" }, 0, 1},
		{"other caller", func(f *candidateCallFixture) { f.argument.Meta[basetypes.MetaCallerCallable] = "other" }, 0, 1},
		{"unrecorded target", func(f *candidateCallFixture) { delete(f.call.Meta, basetypes.MetaCandidateEvidence) }, 0, 0},
		{"unknown position", func(f *candidateCallFixture) { f.call.SourceCol = 0 }, 0, 0},
		{"empty site", func(f *candidateCallFixture) { f.call.Meta[basetypes.MetaCallSiteID] = "" }, 0, 0},
		{"non-string site", func(f *candidateCallFixture) { f.call.Meta[basetypes.MetaCallSiteID] = 1 }, 0, 0},
		{"unowned call", func(f *candidateCallFixture) { delete(f.call.Meta, basetypes.MetaCallableParameterCandidate) }, 0, 0},
		{"foreign scope", func(f *candidateCallFixture) {
			foreignScope, err := scope.BuildScopeID("foreign", "app", ".")
			require.NoError(t, err)
			f.closure.WorkspaceID, f.closure.ScopeID, f.closure.ID = "foreign", foreignScope, ""
			f.closure.InitNodeID()
			evidence := f.call.Meta[basetypes.MetaCandidateEvidence].([]basetypes.CandidateEvidence)
			evidence[0].CandidateID = f.closure.ID
		}, 0, 0},
		{"foreign language", func(f *candidateCallFixture) {
			f.closure.Language, f.closure.ID = basetypes.LanguageJavaScript, ""
			f.closure.InitNodeID()
			evidence := f.call.Meta[basetypes.MetaCandidateEvidence].([]basetypes.CandidateEvidence)
			evidence[0].CandidateID = f.closure.ID
		}, 0, 0},
		{"returned call", func(f *candidateCallFixture) { f.call.Meta[basetypes.MetaReturnUsage] = basetypes.ReturnUsageReturned }, 1, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newCandidateCallFixture(t, tc.change)
			projection, err := ProjectCandidateCall(t.Context(), f.graph, f.call, f.closure.ID)
			require.NoError(t, err)
			var arguments, returns int
			for _, edge := range projection.Edges {
				require.Equal(t, true, edge.Meta[basetypes.MetaQueryCallbackContext])
				require.Equal(t, true, edge.Meta[basetypes.MetaQueryCandidateBranch])
				require.Equal(t, f.closure.ID, edge.Meta[basetypes.MetaCalleeTarget])
				require.Equal(t, f.call.Origin, edge.Origin)
				if edge.Kind == basetypes.EdgeArgOf {
					arguments++
					require.Equal(t, f.source.ID, edge.From)
					require.Equal(t, f.parameter.ID, edge.To)
				}
				if edge.Kind == basetypes.EdgeReturnsTo {
					returns++
					require.Equal(t, f.closure.ID, edge.From)
					require.Contains(t, []string{f.result.ID, f.caller.ID}, edge.To)
				}
			}
			require.Equal(t, tc.arguments, arguments)
			require.Equal(t, tc.returns, returns)
			require.NotContains(t, f.argument.Meta, basetypes.MetaQueryCallbackContext)
			if len(projection.Edges) > 0 {
				require.Positive(t, projection.ReadEdges)
			}
		})
	}
}

type failingCandidateCallReader struct {
	graph_store.ContextGraphReader
	err error
}

// TestProjectCandidateCallAmbiguousSlot refuses to choose between two native parameters.
func TestProjectCandidateCallAmbiguousSlot(t *testing.T) {
	f := newCandidateCallFixture(t, nil)
	other := graph_store.CloneNode(f.parameter)
	other.Name = "other"
	other.ID = ""
	other.InitNodeID()
	require.NoError(t, f.graph.AddBatchContext(t.Context(), []*basetypes.Node{other}, []*basetypes.Edge{{From: other.ID, To: f.closure.ID, Kind: basetypes.EdgeParamOf}}))
	projection, err := ProjectCandidateCall(t.Context(), f.graph, f.call, f.closure.ID)
	require.NoError(t, err)
	for _, edge := range projection.Edges {
		require.NotEqual(t, basetypes.EdgeArgOf, edge.Kind)
	}
	require.Len(t, projection.Edges, 1)
}

// GetNodeContext preserves backend failures at the public projection boundary.
func (r failingCandidateCallReader) GetNodeContext(context.Context, string) (*basetypes.Node, error) {
	return nil, r.err
}

// TestProjectCandidateCallFailures covers absent inputs, malformed evidence, cancellation, and backend errors.
func TestProjectCandidateCallFailures(t *testing.T) {
	f := newCandidateCallFixture(t, nil)
	projection, err := ProjectCandidateCall(t.Context(), nil, f.call, f.closure.ID)
	require.NoError(t, err)
	require.Empty(t, projection.Edges)
	projection, err = ProjectCandidateCall(t.Context(), f.graph, nil, f.closure.ID)
	require.NoError(t, err)
	require.Empty(t, projection.Edges)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = ProjectCandidateCall(ctx, f.graph, f.call, f.closure.ID)
	require.ErrorIs(t, err, context.Canceled)
	want := errors.New("candidate storage unavailable")
	_, err = ProjectCandidateCall(t.Context(), failingCandidateCallReader{f.graph, want}, f.call, f.closure.ID)
	require.ErrorIs(t, err, want)
	f.call.Meta[basetypes.MetaCandidateEvidence] = "malformed"
	_, err = ProjectCandidateCall(t.Context(), f.graph, f.call, f.closure.ID)
	require.Error(t, err)
}
