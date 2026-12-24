package queryserv

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	graphmemory "github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graphquery/chaindedup"
	"github.com/winezer0/codeindex/graph/graphquery/chainfuncsflow"
	"github.com/winezer0/codeindex/ruleengine/resultdedup"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// chainDefinition supplies canonical, scoped source definitions for isolated ownership tests.
func chainDefinition(name string, start, end int) *basetypes.Node {
	scopeID, err := scope.BuildScopeID("chain-workspace", "chain-repo", "chain-project")
	if err != nil {
		panic(err)
	}
	node := &basetypes.Node{Kind: basetypes.KindFunction, Name: name, QualName: "pkg." + name, WorkspaceID: "chain-workspace", RepoPrefix: "chain-repo", ProjectID: "chain-project", ScopeID: scopeID, Language: "go", FilePath: "main.go", StartLine: start, EndLine: end, StartCol: 1, EndCol: 100}
	node.InitNodeID()
	return node
}

// chainService creates an isolated graph without file-system or source-parser dependencies.
func chainService(t *testing.T, nodes ...*basetypes.Node) *Service {
	t.Helper()
	graph := graphmemory.New()
	require.NoError(t, graph.AddBatchContext(t.Context(), nodes, nil))
	service, err := NewService(graph)
	require.NoError(t, err)
	return service
}

// TestChainFactsProjectRealDefinitions checks internal calls and endpoint API preservation.
func TestChainFactsProjectRealDefinitions(t *testing.T) {
	a, b := chainDefinition("A", 1, 10), chainDefinition("B", 12, 30)
	api := chainDefinition("Run", 0, 0)
	api.FilePath, api.StartCol, api.EndCol = "", 0, 0
	api.InitNodeID()
	service := chainService(t, a, b, api)
	path := toolscontract.GraphPath{NodeIDs: []string{a.ID, b.ID, api.ID}, Edges: []toolscontract.EdgeInfo{
		{From: a.ID, To: b.ID, Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 5, SourceCol: 3},
		{From: b.ID, To: api.ID, Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 20, SourceCol: 7},
	}}
	result, err := service.QueryChainFacts(t.Context(), toolscontract.ChainFactsRequest{Path: path})
	require.NoError(t, err)
	require.NotEmpty(t, result.SnapshotIdentity)
	flow, valid := chainfuncsflow.Project(result.Chain)
	require.True(t, valid, "%+v", result.Chain)
	require.Equal(t, []chainfuncsflow.Function{chainFunction(a), chainFunction(b)}, flow.Functions)
	require.Equal(t, []chainfuncsflow.Transition{chainfuncsflow.TransitionCall}, flow.Transitions)
	require.Equal(t, api.ID, flow.EndpointAPI)
	require.Equal(t, chainfuncsflow.Position{File: "main.go", Line: 5, Column: 3}, result.Chain.Nodes[0].Position)
	require.Equal(t, chainfuncsflow.Position{File: "main.go", Line: 20, Column: 7}, result.Chain.Nodes[1].Position)
	raw, err := toolscontract.ChainFromPath(path)
	require.NoError(t, err)
	require.Equal(t, chainfuncsflow.ExactKey(raw), chainfuncsflow.ExactKey(result.Chain))
	require.Equal(t, chainfuncsflow.Position{File: "main.go", Line: 20, Column: 7}, result.Chain.Nodes[2].Position)
	_, err = service.QueryChainFacts(t.Context(), toolscontract.ChainFactsRequest{Path: path, ExpectedSnapshotIdentity: "old-snapshot"})
	require.ErrorIs(t, err, toolscontract.ErrRevisionMismatch)
	path.Truncated = true
	result, err = service.QueryChainFacts(t.Context(), toolscontract.ChainFactsRequest{Path: path})
	require.NoError(t, err)
	require.Empty(t, result.Chain.Nodes)
	_, err = service.QueryChainFacts(t.Context(), toolscontract.ChainFactsRequest{})
	require.Error(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = service.QueryChainFacts(ctx, toolscontract.ChainFactsRequest{Path: path})
	require.ErrorIs(t, err, context.Canceled)
}

// TestChainPreciseOwnershipSeparatesSameLineClosures refuses line-only or ambiguous definitions.
func TestChainPreciseOwnershipSeparatesSameLineClosures(t *testing.T) {
	outer := chainDefinition("outer", 1, 30)
	inner, sibling := chainDefinition("closure-one", 10, 10), chainDefinition("closure-two", 10, 10)
	inner.Kind, inner.StartCol, inner.EndCol = basetypes.KindClosure, 20, 40
	inner.InitNodeID()
	sibling.Kind, sibling.StartCol, sibling.EndCol = basetypes.KindClosure, 50, 80
	sibling.InitNodeID()
	variable := &basetypes.Node{Kind: basetypes.KindVariable, Name: "value", WorkspaceID: outer.WorkspaceID, RepoPrefix: outer.RepoPrefix, ProjectID: outer.ProjectID, ScopeID: outer.ScopeID, Language: "go", FilePath: "main.go", StartLine: 10, EndLine: 10, StartCol: 25, EndCol: 26}
	variable.InitNodeID()
	service := chainService(t, outer, inner, sibling, variable)
	reader := chainFactReader{service: service, nodes: map[string]*basetypes.Node{}, files: map[string][]*basetypes.Node{}}
	owner, err := reader.ownerAt(t.Context(), variable)
	require.NoError(t, err)
	require.Equal(t, inner.ID, owner.ID)
	ambiguous := *inner
	ambiguous.ID = "ambiguous-definition"
	reader.files["main.go"] = []*basetypes.Node{outer, inner, sibling, &ambiguous}
	owner, err = reader.ownerAt(t.Context(), variable)
	require.NoError(t, err)
	require.Nil(t, owner)
	variable.StartCol = 0
	owner, err = reader.ownerAt(t.Context(), variable)
	require.NoError(t, err)
	require.Nil(t, owner)
}

// TestChainTransitionsKeepSelfRecursionAndReturns checks real entry, data slots and external APIs.
func TestChainTransitionsKeepSelfRecursionAndReturns(t *testing.T) {
	function := chainDefinition("A", 1, 30)
	parameter := chainDefinition("p", 2, 2)
	parameter.Kind = basetypes.KindParam
	parameter.InitNodeID()
	external := chainDefinition("API", 0, 0)
	external.FilePath = ""
	external.InitNodeID()
	from := chainfuncsflow.Node{Owner: chainFunction(function)}
	nodes := map[string]*basetypes.Node{function.ID: function, parameter.ID: parameter, external.ID: external}
	for _, test := range []struct {
		name string
		edge toolscontract.EdgeInfo
		want chainfuncsflow.Transition
	}{
		{"self-call", toolscontract.EdgeInfo{Kind: basetypes.EdgeCalls, To: function.ID}, chainfuncsflow.TransitionCall},
		{"goroutine-spawn", toolscontract.EdgeInfo{Kind: basetypes.EdgeSpawns, To: function.ID, Meta: map[string]any{basetypes.MetaMode: basetypes.MetaModeGoroutine}}, chainfuncsflow.TransitionSpawn},
		{"goroutine-call", toolscontract.EdgeInfo{Kind: basetypes.EdgeCalls, To: function.ID, Meta: map[string]any{basetypes.MetaReturnUsage: basetypes.ReturnUsageGoroutine}}, chainfuncsflow.TransitionSpawn},
		{"unknown-spawn", toolscontract.EdgeInfo{Kind: basetypes.EdgeSpawns, To: function.ID}, ""},
		{"invalid-spawn-mode", toolscontract.EdgeInfo{Kind: basetypes.EdgeSpawns, To: function.ID, Meta: map[string]any{basetypes.MetaMode: true}}, ""},
		{"invalid-call-usage", toolscontract.EdgeInfo{Kind: basetypes.EdgeCalls, To: function.ID, Meta: map[string]any{basetypes.MetaReturnUsage: true}}, ""},
		{"explicit-sync-call", toolscontract.EdgeInfo{Kind: basetypes.EdgeCalls, To: function.ID, Meta: map[string]any{basetypes.MetaMode: "sync"}}, chainfuncsflow.TransitionCall},
		{"conflicting-call-mode", toolscontract.EdgeInfo{Kind: basetypes.EdgeCalls, To: function.ID, Meta: map[string]any{basetypes.MetaReturnUsage: basetypes.ReturnUsageGoroutine, basetypes.MetaMode: "sync"}}, ""},
		{"conflicting-spawn-usage", toolscontract.EdgeInfo{Kind: basetypes.EdgeSpawns, To: function.ID, Meta: map[string]any{basetypes.MetaMode: basetypes.MetaModeGoroutine, basetypes.MetaReturnUsage: basetypes.ReturnUsageAssigned}}, ""},
		{"unproven-call-mode", toolscontract.EdgeInfo{Kind: basetypes.EdgeCalls, To: function.ID, Meta: map[string]any{basetypes.MetaMode: basetypes.MetaModeGoroutine}}, ""},
		{"consistent-goroutine-call", toolscontract.EdgeInfo{Kind: basetypes.EdgeCalls, To: function.ID, Meta: map[string]any{basetypes.MetaReturnUsage: basetypes.ReturnUsageGoroutine, basetypes.MetaMode: basetypes.MetaModeGoroutine}}, chainfuncsflow.TransitionSpawn},
		{"external-goroutine", toolscontract.EdgeInfo{Kind: basetypes.EdgeCalls, To: external.ID, Meta: map[string]any{basetypes.MetaReturnUsage: basetypes.ReturnUsageGoroutine}}, ""},
		{"external-call", toolscontract.EdgeInfo{Kind: basetypes.EdgeCalls, To: external.ID}, chainfuncsflow.TransitionLocal},
		{"argument-reentry", toolscontract.EdgeInfo{Kind: basetypes.EdgeArgOf, To: parameter.ID, CallerCallable: function.ID, CallSiteID: "site"}, chainfuncsflow.TransitionCall},
		{"return-reentry", toolscontract.EdgeInfo{Kind: basetypes.EdgeReturnsTo, From: function.ID, CallerCallable: function.ID, CallSiteID: "site"}, chainfuncsflow.TransitionReturn},
		{"argument-without-occurrence", toolscontract.EdgeInfo{Kind: basetypes.EdgeArgOf, To: parameter.ID, CallerCallable: function.ID}, ""},
		{"return-without-occurrence", toolscontract.EdgeInfo{Kind: basetypes.EdgeReturnsTo, From: function.ID, CallerCallable: function.ID}, ""},
		{"external-argument", toolscontract.EdgeInfo{Kind: basetypes.EdgeArgOf, To: external.ID}, chainfuncsflow.TransitionLocal},
		{"external-return", toolscontract.EdgeInfo{Kind: basetypes.EdgeReturnsTo, From: external.ID}, chainfuncsflow.TransitionLocal},
		{"unknown-argument-target", toolscontract.EdgeInfo{Kind: basetypes.EdgeArgOf, To: "absent"}, ""},
		{"unknown-return-source", toolscontract.EdgeInfo{Kind: basetypes.EdgeReturnsTo, From: "absent"}, ""},
		{"local-data", toolscontract.EdgeInfo{Kind: basetypes.EdgeValueFlow}, chainfuncsflow.TransitionLocal},
		{"unknown", toolscontract.EdgeInfo{Kind: basetypes.EdgeExtends}, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			edge := test.edge
			edge.SourceFile = "main.go"
			edge.Line = 5
			edge.SourceCol = 3
			require.Equal(t, test.want, chainTransition(edge, from, from, nodes))
		})
	}
}

// TestChainOwnershipRequiresScope prevents a file-only match from crossing analysis scopes.
func TestChainOwnershipRequiresScope(t *testing.T) {
	body := chainDefinition("Handler", 1, 30)
	site := *body
	site.Kind = basetypes.KindVariable
	site.StartLine, site.EndLine = 5, 5
	site.ScopeID = ""
	reader := chainFactReader{files: map[string][]*basetypes.Node{"main.go": {body}}}
	owner, err := reader.ownerAt(t.Context(), &site)
	require.NoError(t, err)
	require.Nil(t, owner)
	require.False(t, chainContains(body, &site))
	site.ScopeID = "other-scope"
	require.False(t, chainContains(body, &site))
}

// TestChainExternalSourceAndUnknownNodes checks proven callsites and missing definition facts.
func TestChainExternalSourceAndUnknownNodes(t *testing.T) {
	body := chainDefinition("Handler", 1, 30)
	variable := chainDefinition("value", 5, 5)
	variable.Kind, variable.StartCol, variable.EndCol = basetypes.KindVariable, 4, 8
	variable.InitNodeID()
	api := chainDefinition("Input", 0, 0)
	api.FilePath, api.StartCol, api.EndCol = "", 0, 0
	api.InitNodeID()
	service := chainService(t, body, variable, api)
	path := toolscontract.GraphPath{NodeIDs: []string{api.ID, variable.ID}, Edges: []toolscontract.EdgeInfo{{From: api.ID, To: variable.ID, Kind: basetypes.EdgeReturnsTo, SourceFile: "main.go", Line: 5, SourceCol: 4, CallerCallable: body.ID}}}
	result, err := service.QueryChainFacts(t.Context(), toolscontract.ChainFactsRequest{Path: path})
	require.NoError(t, err)
	flow, valid := chainfuncsflow.Project(result.Chain)
	require.True(t, valid)
	require.Equal(t, []chainfuncsflow.Function{chainFunction(body)}, flow.Functions)
	path.Edges[0].SourceCol = 0
	result, err = service.QueryChainFacts(t.Context(), toolscontract.ChainFactsRequest{Path: path})
	require.NoError(t, err)
	_, valid = chainfuncsflow.Project(result.Chain)
	require.False(t, valid)
	reader := chainFactReader{service: service, nodes: map[string]*basetypes.Node{}, files: map[string][]*basetypes.Node{}}
	unknown, err := reader.projectNode(t.Context(), "absent")
	require.NoError(t, err)
	require.Equal(t, chainfuncsflow.Node{ID: "absent"}, unknown)
	outside := *variable
	outside.StartLine, outside.EndLine = 50, 50
	owner, err := reader.ownerAt(t.Context(), &outside)
	require.NoError(t, err)
	require.Nil(t, owner)
	outside.StartLine, outside.EndLine, outside.EndCol = 5, 0, 0
	require.True(t, chainContains(body, &outside))
	outside.EndLine, outside.EndCol = 5, 0
	require.False(t, chainContains(body, &outside))
	require.Empty(t, chainFunction(nil))
	require.Empty(t, chainFunction(variable))
}

// TestChainRouteBindingRequiresTheExactHandler refuses incomplete or mismatched dispatch facts.
func TestChainRouteBindingRequiresTheExactHandler(t *testing.T) {
	handler := chainDefinition("Handler", 10, 30)
	route := chainDefinition("Route", 2, 2)
	route.Kind = basetypes.KindEvent
	route.InitNodeID()
	service := chainService(t, handler, route)
	edge := toolscontract.EdgeInfo{From: route.ID, To: handler.ID, Kind: basetypes.EdgeRouteToHandler, SourceFile: "main.go", Line: 2, SourceCol: 1}
	binding := basetypes.NewAuthoritativeRouteBinding("main.go", 2, "GET /test", route.ID, handler.ID)
	edge.SetFrameworkBinding(binding)
	path := toolscontract.GraphPath{NodeIDs: []string{route.ID, handler.ID}, Edges: []toolscontract.EdgeInfo{edge}}
	result, err := service.QueryChainFacts(t.Context(), toolscontract.ChainFactsRequest{Path: path})
	require.NoError(t, err)
	flow, valid := chainfuncsflow.Project(result.Chain)
	require.True(t, valid)
	require.Equal(t, []chainfuncsflow.Function{chainFunction(handler)}, flow.Functions)
	binding.TargetCallableID = "other-handler"
	path.Edges[0].SetFrameworkBinding(binding)
	result, err = service.QueryChainFacts(t.Context(), toolscontract.ChainFactsRequest{Path: path})
	require.NoError(t, err)
	_, valid = chainfuncsflow.Project(result.Chain)
	require.False(t, valid)
}

// TestAsyncChainSelectionReconcilesRepresentations exercises ownership through both public selectors.
func TestAsyncChainSelectionReconcilesRepresentations(t *testing.T) {
	caller, body := chainDefinition("init", 1, 40), chainDefinition("worker", 5, 30)
	body.Kind, body.StartCol, body.EndCol = basetypes.KindClosure, 3, 5
	body.InitNodeID()
	api := chainDefinition("Getenv", 0, 0)
	api.FilePath, api.StartCol, api.EndCol = "", 0, 0
	api.InitNodeID()
	service := chainService(t, caller, body, api)
	paths := []toolscontract.GraphPath{
		{NodeIDs: []string{caller.ID, body.ID, api.ID}, Edges: []toolscontract.EdgeInfo{
			{From: caller.ID, To: body.ID, Kind: basetypes.EdgeSpawns, SourceFile: "main.go", Line: 5, SourceCol: 3, Meta: map[string]any{basetypes.MetaMode: basetypes.MetaModeGoroutine}},
			{From: body.ID, To: api.ID, Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 20, SourceCol: 7},
		}},
		{NodeIDs: []string{caller.ID, body.ID, api.ID}, Edges: []toolscontract.EdgeInfo{
			{From: caller.ID, To: body.ID, Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 5, SourceCol: 3, CallerCallable: caller.ID, Meta: map[string]any{
				basetypes.MetaReturnUsage:    basetypes.ReturnUsageGoroutine,
				basetypes.MetaCallSourceSpan: basetypes.SyntaxFact{Type: "call_expression", StartByte: 20, EndByte: 200, StartLine: 5, StartCol: 3, EndLine: 30, EndCol: 7},
			}},
			{From: body.ID, To: api.ID, Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 20, SourceCol: 7},
		}},
		{NodeIDs: []string{caller.ID, body.ID, api.ID}, Edges: []toolscontract.EdgeInfo{
			{From: caller.ID, To: body.ID, Kind: basetypes.EdgeSpawns, SourceFile: "main.go", Line: 5, SourceCol: 3, Meta: map[string]any{basetypes.MetaMode: basetypes.MetaModeGoroutine}},
			{From: body.ID, To: api.ID, Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 21, SourceCol: 7},
		}},
	}
	before, err := json.Marshal(paths)
	require.NoError(t, err)
	var inputs []resultdedup.Candidate
	var queries []chaindedup.QueryCandidate
	for index, path := range paths {
		facts, err := service.QueryChainFacts(t.Context(), toolscontract.ChainFactsRequest{Path: path})
		require.NoError(t, err)
		flow, valid := chainfuncsflow.Project(facts.Chain)
		require.True(t, valid)
		require.Equal(t, []chainfuncsflow.Transition{chainfuncsflow.TransitionSpawn}, flow.Transitions)
		key := []string{"a", "b", "c"}[index]
		candidate := chaindedup.Candidate{Nodes: path.NodeIDs, Chain: facts.Chain, StableKey: key, GroupKey: "snapshot"}
		for _, edge := range path.Edges {
			identity, err := edge.EvidenceIdentity()
			require.NoError(t, err)
			candidate.Relations = append(candidate.Relations, chaindedup.Relation{Identity: identity})
		}
		queries = append(queries, chaindedup.QueryCandidate{Candidate: candidate})
		inputs = append(inputs, resultdedup.Candidate{Chain: candidate, Category: "disclosure.information", Matches: []resultdedup.Match{{RuleID: "env", RecordID: key}}})
	}
	// Exact evidence remains distinct; function-flow and nearby steps can reconcile its representations.
	exact, err := resultdedup.DeduplicateRuleResults(inputs, resultdedup.Options{Scheme: resultdedup.SchemeExact})
	require.NoError(t, err)
	require.Len(t, exact, 3)
	selected, err := resultdedup.DeduplicateRuleResults(inputs, resultdedup.Options{})
	require.NoError(t, err)
	require.Len(t, selected, 1)
	require.Equal(t, 0, selected[0].Index)
	require.Equal(t, []resultdedup.Match{{RuleID: "env", RecordID: "a"}, {RuleID: "env", RecordID: "b"}, {RuleID: "env", RecordID: "c"}}, selected[0].Matches)
	require.Equal(t, 20, selected[0].SinkLineMin)
	require.Equal(t, 21, selected[0].SinkLineMax)
	querySelected, err := chaindedup.DeduplicateChains(queries, chaindedup.Options{Steps: []chaindedup.Step{chaindedup.StepFunctionFlow}})
	require.NoError(t, err)
	require.Len(t, querySelected, 1)
	require.Equal(t, 0, querySelected[0].Primary)
	require.Equal(t, []int{1, 2}, querySelected[0].Alternatives)
	// Nearby must work independently: its preset does not execute the broad FunctionFlow step.
	nearby, err := resultdedup.DeduplicateRuleResults(inputs, resultdedup.Options{Scheme: resultdedup.SchemeNearbyLine})
	require.NoError(t, err)
	wantNearby := selected[0]
	wantNearby.Identity = chainfuncsflow.ExactKey(inputs[0].Chain.Chain)
	require.Equal(t, []resultdedup.Selection{wantNearby}, nearby)
	queryNearby, err := chaindedup.DeduplicateChains(queries, chaindedup.Options{Steps: []chaindedup.Step{chaindedup.StepNearbyLine}})
	require.NoError(t, err)
	wantQueryNearby := querySelected[0]
	wantQueryNearby.SinkLineMin, wantQueryNearby.SinkLineMax = 20, 21
	require.Equal(t, []chaindedup.EntrySelection{wantQueryNearby}, queryNearby)
	// Category is still a rule-result boundary, even when execution flow is identical.
	inputs[1].Category = "resource.exhaustion"
	selected, err = resultdedup.DeduplicateRuleResults(inputs, resultdedup.Options{})
	require.NoError(t, err)
	require.Len(t, selected, 2)
	nearby, err = resultdedup.DeduplicateRuleResults(inputs, resultdedup.Options{Scheme: resultdedup.SchemeNearbyLine})
	require.NoError(t, err)
	require.Len(t, nearby, 2)
	require.Equal(t, []resultdedup.Match{inputs[0].Matches[0], inputs[2].Matches[0]}, nearby[0].Matches)
	require.Equal(t, inputs[1].Matches, nearby[1].Matches)
	after, err := json.Marshal(paths)
	require.NoError(t, err)
	require.Equal(t, string(before), string(after))
	// A synchronous call to the same body is a different function flow.
	paths[1].Edges[0].Meta = nil
	facts, err := service.QueryChainFacts(t.Context(), toolscontract.ChainFactsRequest{Path: paths[1]})
	require.NoError(t, err)
	inputs[1].Chain.Chain, inputs[1].Category = facts.Chain, inputs[0].Category
	identity, err := paths[1].Edges[0].EvidenceIdentity()
	require.NoError(t, err)
	inputs[1].Chain.Relations[0].Identity = identity
	selected, err = resultdedup.DeduplicateRuleResults(inputs, resultdedup.Options{})
	require.NoError(t, err)
	require.Len(t, selected, 2)
	nearby, err = resultdedup.DeduplicateRuleResults(inputs, resultdedup.Options{Scheme: resultdedup.SchemeNearbyLine})
	require.NoError(t, err)
	require.Len(t, nearby, 2)
	require.Equal(t, []resultdedup.Match{inputs[0].Matches[0], inputs[2].Matches[0]}, nearby[0].Matches)
	require.Equal(t, inputs[1].Matches, nearby[1].Matches)
}
