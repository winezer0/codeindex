package queryserv

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery/chaindedup"
	"github.com/winezer0/codeindex/graph/graphquery/chainfuncsflow"
	"github.com/winezer0/codeindex/ruleengine/resultdedup"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// dispatchFixture supplies concrete scoped bodies and an occurrence-free derived method hop.
func dispatchFixture() ([]*basetypes.Node, toolscontract.GraphPath) {
	caller, abstract, body := chainDefinition("caller", 1, 10), chainDefinition("Interface.Run", 40, 41), chainDefinition("Concrete.Run", 12, 30)
	abstract.Kind, body.Kind = basetypes.KindMethod, basetypes.KindMethod
	abstract.InitNodeID()
	body.InitNodeID()
	api := chainDefinition("Command", 0, 0)
	api.FilePath, api.StartCol, api.EndCol = "", 0, 0
	api.InitNodeID()
	return []*basetypes.Node{caller, abstract, body, api}, toolscontract.GraphPath{
		NodeIDs: []string{caller.ID, abstract.ID, body.ID, api.ID},
		Edges: []toolscontract.EdgeInfo{
			{From: caller.ID, To: abstract.ID, Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 5, SourceCol: 3},
			{From: abstract.ID, To: body.ID, Kind: basetypes.EdgeMethodDispatchTo, Origin: basetypes.OriginASTInferred, Meta: map[string]any{basetypes.MetaDerivedFrom: basetypes.EdgeImplements}},
			{From: body.ID, To: api.ID, Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 20, SourceCol: 7},
		},
	}
}

// dispatchService checks identical ownership after Memory hydration and SQLite JSON persistence/reopen.
func dispatchService(t *testing.T, sqlite bool, nodes []*basetypes.Node, edges ...*basetypes.Edge) *Service {
	t.Helper()
	var store graph_store.Store = graph_memory.New()
	if sqlite {
		database := filepath.Join(t.TempDir(), "ownership.sqlite")
		first, err := graph_sqlite.Open(database)
		require.NoError(t, err)
		require.NoError(t, first.AddBatchContext(t.Context(), nodes, edges))
		root := nodes[0]
		require.NoError(t, first.SetRepoIndexStateContext(t.Context(), graph_store.RepoIndexState{
			ScopeID: root.ScopeID, WorkspaceID: root.WorkspaceID, RepoPrefix: root.RepoPrefix, ProjectID: root.ProjectID,
			AnalysisContractSnapshot: analysiscontract.ContractSnapshot(),
		}))
		require.NoError(t, first.Close())
		reopened, err := graph_sqlite.Open(database)
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, reopened.Close()) })
		store = reopened
	} else {
		require.NoError(t, store.AddBatchContext(t.Context(), nodes, edges))
	}
	service, err := NewService(store)
	require.NoError(t, err)
	return service
}

// TestDispatchQueryNearbyView consumes the real method projector without changing query evidence.
func TestDispatchQueryNearbyView(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			nodes, _ := dispatchFixture()
			caller, abstract, body, command := nodes[0], nodes[1], nodes[2], nodes[3]
			abstract.Name, abstract.TypeName = "Run", "Runner"
			body.Name, body.TypeName = "Run", "ConcreteRunner"
			abstract.InitNodeID()
			body.InitNodeID()
			ifaceType, implType := chainDefinition("Runner", 40, 41), chainDefinition("ConcreteRunner", 12, 30)
			ifaceType.Kind, implType.Kind = basetypes.KindType, basetypes.KindType
			ifaceType.InitNodeID()
			implType.InitNodeID()
			output := *command
			output.Name, output.QualName = "CombinedOutput", "pkg.CombinedOutput"
			output.InitNodeID()
			nodes = append(nodes, ifaceType, implType, &output)
			// Use canonical target descriptors for every stored relation.
			edges := []*basetypes.Edge{
				{From: caller.ID, To: basetypes.ToNodeFromID(abstract.ID).ToNodeID(), Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved, SourceFile: "main.go", Line: 5, SourceCol: 3},
				{From: body.ID, To: basetypes.ToNodeFromID(command.ID).ToNodeID(), Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved, SourceFile: "main.go", Line: 20, SourceCol: 7},
				{From: body.ID, To: basetypes.ToNodeFromID(output.ID).ToNodeID(), Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved, SourceFile: "main.go", Line: 21, SourceCol: 7},
				{From: implType.ID, To: basetypes.ToNodeFromID(ifaceType.ID).ToNodeID(), Kind: basetypes.EdgeImplements},
				{From: abstract.ID, To: basetypes.ToNodeFromID(ifaceType.ID).ToNodeID(), Kind: basetypes.EdgeMemberOf},
				{From: body.ID, To: basetypes.ToNodeFromID(implType.ID).ToNodeID(), Kind: basetypes.EdgeMemberOf},
			}
			service := dispatchService(t, backend == "sqlite", nodes, edges...)
			request := toolscontract.FlowPathRequest{SourceIDs: []string{caller.ID}, TargetIDs: []string{command.ID, output.ID},
				FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall, MaxDepth: 10, Limit: 10}}
			raw, err := service.QueryFlowPaths(t.Context(), request)
			require.NoError(t, err)
			// Compare equally warm projections; the first query includes dispatch-index construction reads.
			raw, err = service.QueryFlowPaths(t.Context(), request)
			require.NoError(t, err)
			require.Len(t, raw.Paths, 2)
			for _, path := range raw.Paths {
				require.Equal(t, []string{caller.ID, abstract.ID, body.ID}, path.NodeIDs[:3])
				require.Equal(t, basetypes.EdgeMethodDispatchTo, path.Edges[1].Kind)
				require.Empty(t, path.Edges[1].SourceFile)
				require.Zero(t, path.Edges[1].Line)
			}
			request.ResultDedupSteps = []chaindedup.Step{chaindedup.StepNearbyLine}
			view, err := service.QueryFlowPaths(t.Context(), request)
			require.NoError(t, err)
			require.Len(t, view.PathSelection, 1)
			require.Equal(t, 20, view.PathSelection[0].SinkLineMin)
			require.Equal(t, 21, view.PathSelection[0].SinkLineMax)
			view.PathSelection, view.EffectiveOptions.ResultDedupSteps = nil, nil
			require.Equal(t, raw, view, "budgets, pairs, gaps, proof and original paths remain unchanged")
		})
	}
}

// TestDispatchNearbySelection checks projection-only reconciliation through both public selectors.
func TestDispatchNearbySelection(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			nodes, path := dispatchFixture()
			service := dispatchService(t, backend == "sqlite", nodes)
			encoded, err := json.Marshal(path)
			require.NoError(t, err)
			var repeated toolscontract.GraphPath
			require.NoError(t, json.Unmarshal(encoded, &repeated))
			repeated.Edges[2].Line = 21
			queries := make([]chaindedup.QueryCandidate, 2)
			rules := make([]resultdedup.Candidate, 2)
			for index, current := range []toolscontract.GraphPath{path, repeated} {
				facts, err := service.QueryChainFacts(t.Context(), toolscontract.ChainFactsRequest{Path: current})
				require.NoError(t, err)
				flow, valid := chainfuncsflow.Project(facts.Chain)
				require.True(t, valid, "%+v", facts.Chain)
				require.Equal(t, []chainfuncsflow.Function{chainFunction(nodes[0]), chainFunction(nodes[2])}, flow.Functions)
				require.Equal(t, []chainfuncsflow.Transition{chainfuncsflow.TransitionCall}, flow.Transitions)
				require.Empty(t, chainfuncsflow.ExactKey(facts.Chain))
				require.Empty(t, facts.Chain.Edges[1].Identity)
				require.NotEmpty(t, facts.Chain.Edges[1].ProjectionIdentity)
				require.Equal(t, chainfuncsflow.Position{File: "main.go", Line: 5, Column: 3}, facts.Chain.Nodes[1].Position)
				queries[index] = chaindedup.QueryCandidate{Candidate: chaindedup.Candidate{Chain: facts.Chain, Nodes: current.NodeIDs, GroupKey: "snapshot", StableKey: string(rune('a' + index))}}
				rules[index] = resultdedup.Candidate{Chain: queries[index].Candidate, Category: "command-injection", Matches: []resultdedup.Match{{RuleID: string(rune('a' + index))}}}
			}
			got, err := chaindedup.DeduplicateChains(queries, chaindedup.Options{Steps: []chaindedup.Step{chaindedup.StepNearbyLine}})
			require.NoError(t, err)
			require.Equal(t, []chaindedup.EntrySelection{{Primary: 0, Alternatives: []int{1}, SinkLineMin: 20, SinkLineMax: 21}}, got)
			selected, err := resultdedup.DeduplicateRuleResults(rules, resultdedup.Options{Steps: []chaindedup.Step{chaindedup.StepNearbyLine}})
			require.NoError(t, err)
			require.Equal(t, []resultdedup.Selection{{Index: 0, SinkLineMin: 20, SinkLineMax: 21,
				DuplicateChains: []string{chainfuncsflow.Description(queries[1].Candidate.Chain)},
				Matches:         []resultdedup.Match{{RuleID: "a"}, {RuleID: "b"}}}}, selected)
			exact, err := chaindedup.DeduplicateChains(queries, chaindedup.Options{Steps: []chaindedup.Step{chaindedup.StepExact}})
			require.NoError(t, err)
			require.Equal(t, []chaindedup.EntrySelection{{Primary: 0}, {Primary: 1}}, exact)
			after, err := json.Marshal(path)
			require.NoError(t, err)
			require.Equal(t, encoded, after)
		})
	}
}

// TestDispatchUnknownFactsStayIndependent rejects inferred coordinates and unbound method selections.
func TestDispatchUnknownFactsStayIndependent(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func([]*basetypes.Node, *toolscontract.GraphPath)
	}{
		{"detached", func(_ []*basetypes.Node, p *toolscontract.GraphPath) { p.NodeIDs, p.Edges = p.NodeIDs[1:], p.Edges[1:] }},
		{"missing-derived", func(_ []*basetypes.Node, p *toolscontract.GraphPath) { p.Edges[1].Meta = nil }},
		{"other-origin", func(_ []*basetypes.Node, p *toolscontract.GraphPath) { p.Edges[1].Origin = basetypes.OriginASTResolved }},
		{"reverse", func(_ []*basetypes.Node, p *toolscontract.GraphPath) {
			p.Edges[1].TraversalDirection = toolscontract.FlowDirectionReverse
		}},
		{"unknown-direction", func(_ []*basetypes.Node, p *toolscontract.GraphPath) { p.Edges[1].TraversalDirection = "unknown" }},
		{"conflicting-site", func(_ []*basetypes.Node, p *toolscontract.GraphPath) {
			p.Edges[1].SourceFile = "main.go"
			p.Edges[1].Line = 6
			p.Edges[1].SourceCol = 3
		}},
		{"missing-call-site", func(_ []*basetypes.Node, p *toolscontract.GraphPath) { p.Edges[0].SourceCol = 0 }},
		{"wrong-caller-body", func(_ []*basetypes.Node, p *toolscontract.GraphPath) { p.Edges[0].Line = 20 }},
		{"wrong-caller-id", func(n []*basetypes.Node, p *toolscontract.GraphPath) { p.Edges[0].CallerCallable = n[2].ID }},
		{"cross-scope", func(n []*basetypes.Node, p *toolscontract.GraphPath) {
			n[1].ProjectID = "other-project"
			var err error
			n[1].ScopeID, err = scope.BuildScopeID(n[1].WorkspaceID, n[1].RepoPrefix, n[1].ProjectID)
			require.NoError(t, err)
			n[1].InitNodeID()
			p.NodeIDs[1], p.Edges[0].To, p.Edges[1].From = n[1].ID, n[1].ID, n[1].ID
		}},
		{"unknown-target-definition", func(n []*basetypes.Node, _ *toolscontract.GraphPath) { n[2].EndCol = 0 }},
	} {
		t.Run(test.name, func(t *testing.T) {
			nodes, path := dispatchFixture()
			test.change(nodes, &path)
			facts, err := chainService(t, nodes...).QueryChainFacts(t.Context(), toolscontract.ChainFactsRequest{Path: path})
			require.NoError(t, err)
			_, valid := chainfuncsflow.Project(facts.Chain)
			require.False(t, valid)
		})
	}
}

// TestFrameworkEntryOwnership binds only complete authoritative contracts to their local callback body.
func TestFrameworkEntryOwnership(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*basetypes.FrameworkBinding)
		valid  bool
	}{
		{"authoritative", func(*basetypes.FrameworkBinding) {}, true},
		{"candidate", func(b *basetypes.FrameworkBinding) { b.Status = basetypes.FrameworkBindingCandidate }, false},
		{"wrong-source", func(b *basetypes.FrameworkBinding) { b.SourceContractID = "other" }, false},
		{"wrong-target", func(b *basetypes.FrameworkBinding) { b.TargetCallableID = "other" }, false},
		{"unknown-registration", func(b *basetypes.FrameworkBinding) { b.RegistrationID = "" }, false},
		{"unknown-dispatch", func(b *basetypes.FrameworkBinding) { b.DispatchID = "" }, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			handler, contract := chainDefinition("callback", 10, 30), chainDefinition("event", 2, 2)
			contract.Kind = basetypes.KindContract
			contract.InitNodeID()
			binding := basetypes.NewAuthoritativeRouteBinding("main.go", 2, "callback-one", contract.ID, handler.ID)
			binding.Kind = basetypes.FrameworkBindingCallback
			test.change(&binding)
			edge := toolscontract.EdgeInfo{From: contract.ID, To: handler.ID, Kind: basetypes.EdgeFrameworkEntry, SourceFile: "main.go", Line: 2, SourceCol: 1}
			edge.SetFrameworkBinding(binding)
			path := toolscontract.GraphPath{NodeIDs: []string{contract.ID, handler.ID}, Edges: []toolscontract.EdgeInfo{edge}}
			facts, err := chainService(t, handler, contract).QueryChainFacts(t.Context(), toolscontract.ChainFactsRequest{Path: path})
			require.NoError(t, err)
			flow, valid := chainfuncsflow.Project(facts.Chain)
			require.Equal(t, test.valid, valid)
			if valid {
				require.Equal(t, []chainfuncsflow.Function{chainFunction(handler)}, flow.Functions)
			}
		})
	}
}
