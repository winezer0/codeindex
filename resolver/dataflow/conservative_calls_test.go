package dataflow

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/languages/golang"
	"github.com/winezer0/parser/modelutils/valueflow"
	"github.com/winezer0/parser/pipeline"
)

// TestConservativeCalls checks exact invocation, slot, scope, feature gating and serialized diagnostics.
func TestConservativeCalls(t *testing.T) {
	for _, name := range []string{"opaque", "request source", "base", "other call", "other owner", "other scope", "other callee", "local body", "local closure", "cancelled", "budget", "limit error"} {
		t.Run(name, func(t *testing.T) {
			graph := graph_memory.New()
			scopeID, err := scope.BuildScopeID("test", "app", ".")
			require.NoError(t, err)
			ids := map[string]string{}
			for _, label := range []string{"owner", "input", "output", "error"} {
				node := &basetypes.Node{Name: label, Kind: basetypes.KindLocal, Language: basetypes.LanguageGo, FilePath: "flow.go",
					ScopeID: scopeID, WorkspaceID: "test", RepoPrefix: "app", ProjectID: ".", UnitID: "app", StartLine: 1, StartCol: 1,
					Meta: map[string]any{basetypes.MetaConservativeValueFlow: name != "base"}}
				if label == "owner" {
					node.Kind = basetypes.KindFunction
				}
				if label == "input" && name == "other scope" {
					node.ScopeID, err = scope.BuildScopeID("foreign", "app", ".")
					require.NoError(t, err)
					node.WorkspaceID = "foreign"
				}
				node.InitNodeID()
				ids[label] = node.ID
				require.NoError(t, graph.AddNodeContext(t.Context(), node))
			}
			target := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "opaque", PkgName: "example/opaque", Language: basetypes.LanguageGo, ScopeID: scopeID}
			if name == "local body" || name == "local closure" {
				node := &basetypes.Node{Name: "opaque", Kind: basetypes.KindFunction, Language: basetypes.LanguageGo, ScopeID: scopeID,
					WorkspaceID: "test", RepoPrefix: "app", ProjectID: ".", UnitID: "app", ModuleClass: basetypes.ModuleLocalProject}
				if name == "local closure" {
					node.Kind, node.ModuleClass = basetypes.KindClosure, basetypes.ModuleUnknown
					node.FilePath, node.StartLine = "flow.go", 1
				}
				node.InitNodeID()
				target = node.IdentityTarget()
				require.NoError(t, graph.AddNodeContext(t.Context(), node))
			}
			call := &basetypes.Edge{From: ids["owner"], Kind: basetypes.EdgeCalls, SourceFile: "flow.go", Line: 3, SourceCol: 5,
				Meta: map[string]any{basetypes.MetaCallerCallable: ids["owner"], basetypes.MetaCallSiteID: "site", basetypes.MetaOccurrenceID: "occurrence"}}
			call.SetTarget(target)
			if name == "local closure" {
				call.ResolutionState = basetypes.ResolutionResolved
			}
			argument := graph_store.CloneEdge(call)
			argument.From, argument.Kind = ids["input"], basetypes.EdgeArgOf
			argument.Meta[basetypes.MetaArgIndex] = 1
			switch name {
			case "other call":
				argument.Meta[basetypes.MetaCallSiteID] = "different"
			case "other owner":
				argument.Meta[basetypes.MetaCallerCallable] = "different"
			}
			require.NoError(t, graph.AddEdgeContext(t.Context(), call))
			require.NoError(t, graph.AddEdgeContext(t.Context(), argument))
			for position, label := range []string{"output", "error"} {
				result := graph_store.CloneEdge(call)
				result.From, result.Kind = ids["owner"], basetypes.EdgeReturnsTo
				result.SetTargetID(ids[label])
				if name == "other callee" {
					result.From = ids["input"]
				}
				result.Meta[basetypes.MetaReturnPosition] = position
				if name == "request source" && position == 0 {
					result.Meta[basetypes.MetaSemanticCategory] = analysiscontract.SemanticCategoryQueryGet
				}
				require.NoError(t, graph.AddEdgeContext(t.Context(), result))
			}
			ctx := t.Context()
			if name == "cancelled" {
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			var limits LocationLimitResolver
			if name == "budget" {
				limits = func(string) (valueflow.Limits, error) { return valueflow.Limits{MaxStates: 1}, nil }
			}
			if name == "limit error" {
				limits = func(string) (valueflow.Limits, error) { return valueflow.Limits{MaxStates: -1}, nil }
			}
			err = materializeConservativeCalls(ctx, graph, limits)
			if name == "cancelled" {
				require.ErrorIs(t, err, context.Canceled)
				return
			}
			if name == "budget" {
				require.EqualError(t, err, basetypes.GapValueBindingBudget)
				return
			}
			if name == "limit error" {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			sequence, err := graph_store.ReadEdgesByKindStrict(t.Context(), graph, basetypes.EdgeValueFlow)
			require.NoError(t, err)
			var observed []*basetypes.Edge
			for edge := range sequence {
				observed = append(observed, edge)
			}
			if name != "opaque" && name != "request source" {
				require.Empty(t, observed)
				return
			}
			if name == "request source" {
				require.Len(t, observed, 1)
				require.Equal(t, ids["error"], observed[0].To, "unrecognized return slots must retain opaque fallback")
				returns, readErr := graph_store.ReadEdgesByKindStrict(t.Context(), graph, basetypes.EdgeReturnsTo)
				require.NoError(t, readErr)
				var sourceReturn *basetypes.Edge
				for edge := range returns {
					if edge.To == ids["output"] {
						sourceReturn = edge
						break
					}
				}
				require.NotNil(t, sourceReturn)
				require.True(t, analysiscontract.IsRequestSourceReturn(sourceReturn))
				require.NotContains(t, sourceReturn.Meta, basetypes.MetaCandidate)
				require.NotContains(t, sourceReturn.Meta, basetypes.MetaValueProof)
				require.NotContains(t, sourceReturn.Meta, basetypes.MetaValueAssumption)
				return
			}
			require.Len(t, observed, 2)
			for _, edge := range observed {
				require.Equal(t, ids["input"], edge.From)
				require.Equal(t, basetypes.ValueAssumptionOpaqueCall, edge.Meta[basetypes.MetaValueAssumption])
				require.Equal(t, basetypes.ValueProofCandidate, edge.Meta[basetypes.MetaValueProof])
			}
			owner, err := graph_store.ReadNodeStrict(t.Context(), graph, ids["owner"])
			require.NoError(t, err)
			encoded, err := json.Marshal(owner)
			require.NoError(t, err)
			var restored basetypes.Node
			require.NoError(t, json.Unmarshal(encoded, &restored))
			diagnostics, err := basetypes.ValueFlowDiagnostics(&restored)
			require.NoError(t, err)
			require.Len(t, diagnostics, 2)
			require.Equal(t, basetypes.GapOpaqueValueFlow, diagnostics[0].Code)
			require.NoError(t, materializeConservativeCalls(t.Context(), graph, nil))
		})
	}
}

func TestResolvedCallResultBindsExactOpaqueParserPlaceholder(t *testing.T) {
	tests := []struct {
		name        string
		callSite    string
		caller      string
		callee      string
		returnIndex bool
		callState   basetypes.ResolutionState
		wantBinding bool
	}{
		{name: "exact call result", callSite: "site", caller: "owner", callee: "query", returnIndex: true, callState: basetypes.ResolutionResolved, wantBinding: true},
		{name: "resolved external target", callSite: "site", caller: "owner", callee: "query", returnIndex: true, callState: basetypes.ResolutionExternal, wantBinding: true},
		{name: "ambiguous call target", callSite: "site", caller: "owner", callee: "query", returnIndex: true, callState: basetypes.ResolutionAmbiguous},
		{name: "different call site", callSite: "other", caller: "owner", callee: "query", returnIndex: true},
		{name: "different caller", callSite: "site", caller: "other", callee: "query", returnIndex: true},
		{name: "incompatible target", callSite: "site", caller: "owner", callee: "lookup", returnIndex: true},
		{name: "missing return slot", callSite: "site", caller: "owner", callee: "query"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			graph := graph_memory.New()
			scopeID, err := scope.BuildScopeID("test", "app", ".")
			require.NoError(t, err)
			newNode := func(name string, kind basetypes.NodeKind) *basetypes.Node {
				node := &basetypes.Node{Name: name, Kind: kind, Language: basetypes.LanguageGo, FilePath: "flow.go",
					ScopeID: scopeID, WorkspaceID: "test", RepoPrefix: "app", ProjectID: ".", UnitID: "app", Meta: map[string]any{}}
				node.InitNodeID()
				return node
			}
			owner, result := newNode("owner", basetypes.KindFunction), newNode("$call_result", basetypes.KindLocal)
			unresolved := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Query", PkgName: "example/gin", TypeName: "Context", Language: basetypes.LanguageGo, ScopeID: scopeID}.InitToNodeID()
			resolved := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Query", PkgName: "example/gin", TypeName: "Context", Language: basetypes.LanguageGo, ScopeID: scopeID, IsResolved: true}.InitToNodeID()
			if test.callee == "lookup" {
				unresolved = basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Lookup", PkgName: "example/gin", TypeName: "Context", Language: basetypes.LanguageGo, ScopeID: scopeID}.InitToNodeID()
			}
			target := &basetypes.Node{ID: resolved, Name: "Query", Kind: basetypes.KindMethod, Language: basetypes.LanguageGo,
				PkgName: "example/gin", TypeName: "Context", ScopeID: scopeID, WorkspaceID: "test", RepoPrefix: "app", ProjectID: ".",
				ModuleClass: basetypes.ModuleDependency, Meta: map[string]any{}}
			for _, node := range []*basetypes.Node{owner, result, target} {
				require.NoError(t, graph.AddNodeContext(t.Context(), node))
			}
			call := &basetypes.Edge{From: owner.ID, To: resolved, Kind: basetypes.EdgeCalls, SourceFile: "flow.go", Line: 8, SourceCol: 4,
				ResolutionState: test.callState,
				Meta: map[string]any{basetypes.MetaCallerCallable: owner.ID, basetypes.MetaCalleeTarget: resolved,
					basetypes.MetaCallSiteID: "site", basetypes.MetaOccurrenceID: "occurrence"}}
			placeholder := graph_store.CloneEdge(call)
			placeholder.From, placeholder.To, placeholder.Kind = owner.ID, result.ID, basetypes.EdgeReturnsTo
			placeholder.Meta[basetypes.MetaCalleeTarget] = unresolved
			placeholder.Meta[basetypes.MetaReturnsToCall] = true
			placeholder.Meta[basetypes.MetaValueProof] = basetypes.ValueProofCandidate
			placeholder.Meta[basetypes.MetaValueAssumption] = basetypes.ValueAssumptionOpaqueCall
			placeholder.Meta[basetypes.MetaCandidate] = true
			placeholder.Origin = basetypes.OriginASTInferred
			if test.callSite != "site" {
				placeholder.Meta[basetypes.MetaCallSiteID] = test.callSite
			}
			if test.caller != "owner" {
				placeholder.Meta[basetypes.MetaCallerCallable] = test.caller
			}
			if test.returnIndex {
				placeholder.Meta[basetypes.MetaReturnPosition] = 0
			}
			require.NoError(t, graph.AddEdgeContext(t.Context(), call))
			require.NoError(t, graph.AddEdgeContext(t.Context(), placeholder))

			require.NoError(t, MaterializeExternalCallsWithPolicy(t.Context(), graph, MaterializationPolicy{}))
			edges, err := graph_store.ReadEdgesByKindStrict(t.Context(), graph, basetypes.EdgeReturnsTo)
			require.NoError(t, err)
			var bound *basetypes.Edge
			for edge := range edges {
				if edge.From == resolved && edge.To == result.ID {
					bound = edge
				}
			}
			if !test.wantBinding {
				require.Nil(t, bound)
				return
			}
			require.NotNil(t, bound)
			require.Equal(t, resolved, bound.Meta[basetypes.MetaCalleeTarget])
			require.Equal(t, true, bound.Meta[basetypes.MetaReturnsToCall])
			require.Equal(t, 0, bound.Meta[basetypes.MetaReturnPosition])
			require.Equal(t, basetypes.ResolutionResolved, bound.ResolutionState)
			require.Equal(t, basetypes.OriginASTInferred, bound.Origin)
			require.NotContains(t, bound.Meta, basetypes.MetaCandidate)
			require.NotContains(t, bound.Meta, basetypes.MetaValueProof)
			require.NotContains(t, bound.Meta, basetypes.MetaValueAssumption)
		})
	}
}

func TestGinQueryParserPlaceholderBindsResolvedSourceResult(t *testing.T) {
	fixturePath, err := testfixture.Path(filepath.Join("others", "go-sec-code", "pkg", "handler", "unsafe", "sqli.go"))
	require.NoError(t, err)
	source, err := os.ReadFile(fixturePath)
	require.NoError(t, err)
	options := pipeline.FullValueFlowOptions()
	options.DisabledStages = map[pipeline.StageID]bool{pipeline.StageBaseValueFlow: true}
	extraction, err := golang.NewGoExtractorWithOptions(options).Extract("sqli.go", source, nil)
	require.NoError(t, err)
	var call, placeholder *basetypes.Edge
	querySQL := ""
	for _, edge := range extraction.Edges {
		if edge.Kind == basetypes.EdgeCalls && edge.Line == 20 && extraction.EdgeTargetIdentity(edge).SymbolName() == "Query" {
			call = edge
		}
		if edge.Kind == basetypes.EdgeReturnsTo && edge.Line == 20 && edge.Meta[basetypes.MetaReturnsToCall] == true {
			placeholder = edge
		}
	}
	require.NotNil(t, call)
	require.NotNil(t, placeholder)
	for _, node := range extraction.Nodes {
		if node.Name == "querySQL" && node.Kind == basetypes.KindLocal {
			querySQL = node.ID
		}
	}
	require.NotEmpty(t, querySQL)
	var assignment *basetypes.Edge
	for _, edge := range extraction.Edges {
		if edge.Kind == basetypes.EdgeValueFlow && edge.From == placeholder.To && edge.To == querySQL {
			assignment = edge
			break
		}
	}
	require.NotNil(t, assignment)
	unresolved, _ := placeholder.Meta[basetypes.MetaCalleeTarget].(string)
	require.Equal(t, call.To, unresolved)
	require.True(t, call.HasUnresolvedTarget())

	var owner *basetypes.Node
	for _, node := range extraction.Nodes {
		if node.ID == call.From {
			owner = node
			break
		}
	}
	require.NotNil(t, owner)
	originalOwnerID := owner.ID
	owner.ScopeID, err = scope.BuildScopeID("test", "app", ".")
	require.NoError(t, err)
	owner.WorkspaceID = "test"
	owner.RepoPrefix = "app"
	owner.ProjectID = "."
	owner.UnitID = "app"
	owner.InitNodeID()
	call.From = owner.ID
	if call.Meta == nil {
		call.Meta = map[string]any{}
	}
	call.Meta[basetypes.MetaCallerCallable] = owner.ID
	placeholder.From = owner.ID
	placeholder.Meta[basetypes.MetaCallerCallable] = owner.ID
	arity := basetypes.ExactArity(1)
	resolved := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Query", QualName: "github.com/gin-gonic/gin.Context.Query",
		PkgName: "github.com/gin-gonic/gin", TypeName: "Context", Language: basetypes.LanguageGo, ScopeID: owner.ScopeID,
		ArgCount: &arity, IsResolved: true}.ToNodeID()
	if target, ok := call.UnresolvedTargetInfo(); !ok || target.SymbolName() != "Query" {
		t.Fatalf("parser call target %q is incompatible with exact Gin Query endpoint %q", call.To, resolved)
	}
	gotTarget, targetState := callResultTarget(call, owner)
	if gotTarget.ID != resolved || targetState != basetypes.ResolutionUnresolved {
		t.Fatalf("typed exact call target = (%q, %q), want (%q, unresolved)", gotTarget.ID, targetState, resolved)
	}
	if !sameCandidateCall(call, placeholder) {
		t.Fatalf("parser call and return placeholder do not share the exact callsite: call=%+v placeholder=%+v", call, placeholder)
	}
	if _, ok := resolvedCallResultBinding(call, placeholder, gotTarget.ID, targetState); !ok {
		t.Fatalf("exact call result placeholder was rejected: call=%+v placeholder=%+v", call, placeholder)
	}
	if bindings := callResultBindingsForInvocation(call, gotTarget, targetState, []*basetypes.Edge{placeholder}); len(bindings) != 1 {
		t.Fatalf("typed exact call result bindings = %d, want one; call=%+v placeholder=%+v", len(bindings), call, placeholder)
	}
	graph := graph_memory.New()
	for _, node := range extraction.Nodes {
		if node.ID == originalOwnerID || (node.ID != placeholder.To && node.ID != querySQL) {
			continue
		}
		copy := graph_store.CloneNode(node)
		copy.AccessScopes = nil
		copy.AccessScopeState = ""
		require.NoError(t, graph.AddNodeContext(t.Context(), copy))
	}
	ownerCopy := graph_store.CloneNode(owner)
	ownerCopy.AccessScopes = nil
	ownerCopy.AccessScopeState = ""
	require.NoError(t, graph.AddNodeContext(t.Context(), ownerCopy))
	for _, edge := range []*basetypes.Edge{call, placeholder, assignment} {
		copy := graph_store.CloneEdge(edge)
		require.NoError(t, graph.AddEdgeContext(t.Context(), copy))
	}
	require.NoError(t, MaterializeExternalCallsWithPolicy(t.Context(), graph, MaterializationPolicy{}))
	returns, err := graph_store.ReadEdgesByKindStrict(t.Context(), graph, basetypes.EdgeReturnsTo)
	require.NoError(t, err)
	var bound *basetypes.Edge
	for edge := range returns {
		if edge.From == resolved && edge.To == placeholder.To && edge.SourceFile == placeholder.SourceFile && edge.Line == placeholder.Line {
			bound = edge
			break
		}
	}
	require.NotNil(t, bound, "exact typed Gin Query call must bind the parser's nested return placeholder")
	require.Equal(t, basetypes.ResolutionUnresolved, bound.ResolutionState, "typed identity binding must retain unresolved resolution state")
	require.Equal(t, unresolved, bound.Meta[basetypes.MetaCalleeTarget], "binding must retain the parser's unresolved target evidence")
}

func TestResolvedCallResultBindingAcceptsWildcardOnlyForExactOccurrence(t *testing.T) {
	owner := (basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "handle", FilePath: "main.go", StartLine: 4,
		StartCol: 1, ScopeID: "scope", Language: basetypes.LanguageGo, IsResolved: true}).InitToNodeID()
	resolved := (basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Build", TypeName: "Builder", PkgName: "net/http",
		Language: basetypes.LanguageGo, ScopeID: "scope", IsResolved: true}).InitToNodeID()
	site, occurrence := "site", "site\x00span:20:35"
	call := &basetypes.Edge{From: owner, To: resolved, Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 8, SourceCol: 5,
		ResolutionState: basetypes.ResolutionResolved, Meta: map[string]any{basetypes.MetaCallerCallable: owner,
			basetypes.MetaCallSiteID: site, basetypes.MetaOccurrenceID: occurrence}}
	wildcardTarget := (basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Build", TypeName: "*",
		PkgName: "*", Language: basetypes.LanguageGo, ScopeID: "scope"}).InitToNodeID()
	placeholder := &basetypes.Edge{From: owner, To: "result", Kind: basetypes.EdgeReturnsTo, SourceFile: "main.go", Line: 8, SourceCol: 5,
		Meta: map[string]any{basetypes.MetaCallerCallable: owner, basetypes.MetaCallSiteID: site, basetypes.MetaOccurrenceID: occurrence,
			basetypes.MetaCalleeTarget:  wildcardTarget,
			basetypes.MetaReturnsToCall: true, basetypes.MetaReturnPosition: 0, basetypes.MetaCandidate: true,
			basetypes.MetaValueProof: basetypes.ValueProofCandidate, basetypes.MetaValueAssumption: basetypes.ValueAssumptionOpaqueCall}}

	placeholder.From = resolved
	placeholder.Meta[basetypes.MetaCalleeTarget] = resolved
	if _, ok := resolvedCallResultBinding(call, placeholder, resolved, basetypes.ResolutionResolved); !ok {
		t.Fatal("exact concrete parser call target was not bound to its invocation")
	}

	placeholder.From = wildcardTarget
	placeholder.Meta[basetypes.MetaCalleeTarget] = wildcardTarget
	if _, ok := resolvedCallResultBinding(call, placeholder, resolved, basetypes.ResolutionResolved); !ok {
		t.Fatal("exact wildcard parser placeholder was not bound to its resolved invocation")
	}
	conflictingTarget := (basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Build", PkgName: "example.org/other",
		Language: basetypes.LanguageGo, ScopeID: "scope"}).InitToNodeID()
	placeholder.From = conflictingTarget
	placeholder.Meta[basetypes.MetaCalleeTarget] = conflictingTarget
	if _, ok := resolvedCallResultBinding(call, placeholder, resolved, basetypes.ResolutionResolved); ok {
		t.Fatal("a known conflicting package acquired this call result")
	}
	placeholder.From = wildcardTarget
	placeholder.Meta[basetypes.MetaCalleeTarget] = wildcardTarget
	placeholder.Meta[basetypes.MetaOccurrenceID] = "site\x00span:36:48"
	if _, ok := resolvedCallResultBinding(call, placeholder, resolved, basetypes.ResolutionResolved); ok {
		t.Fatal("a different occurrence acquired this call result")
	}
}

func TestExactContentModelAppliesOutsideConservativeCandidateSet(t *testing.T) {
	graph := graph_memory.New()
	scopeID, err := scope.BuildScopeID("test", "app", ".")
	require.NoError(t, err)
	newNode := func(name string, kind basetypes.NodeKind) *basetypes.Node {
		node := &basetypes.Node{Name: name, Kind: kind, Language: basetypes.LanguageGo, FilePath: "flow.go",
			ScopeID: scopeID, WorkspaceID: "test", RepoPrefix: "app", ProjectID: ".", UnitID: "app", StartLine: 1, StartCol: 1,
			Meta: map[string]any{}}
		node.InitNodeID()
		return node
	}
	owner, input, output := newNode("owner", basetypes.KindFunction), newNode("host", basetypes.KindLocal), newNode("command", basetypes.KindLocal)
	arity := basetypes.ExactArity(2)
	target := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Sprintf", QualName: "fmt.Sprintf", PkgName: "fmt",
		Language: basetypes.LanguageGo, SystemLayer: basetypes.SystemLayerStdlib, ScopeID: scopeID, ArgCount: &arity, IsResolved: true}.ToNodeID()
	targetNode := &basetypes.Node{ID: target, Name: "Sprintf", QualName: "fmt.Sprintf", Kind: basetypes.KindFunction,
		Language: basetypes.LanguageGo, ModuleClass: basetypes.ModuleStandardLibrary, SystemLayer: basetypes.SystemLayerStdlib,
		PkgName: "fmt", ScopeID: scopeID, WorkspaceID: "test", RepoPrefix: "app", ProjectID: ".", ArgCount: &arity, Meta: map[string]any{}}
	for _, node := range []*basetypes.Node{owner, input, output, targetNode} {
		require.NoError(t, graph.AddNodeContext(t.Context(), node))
	}
	call := &basetypes.Edge{From: owner.ID, To: target, Kind: basetypes.EdgeCalls, SourceFile: "flow.go", Line: 3, SourceCol: 5,
		TargetModuleClass: basetypes.ModuleStandardLibrary, ArgCount: &arity,
		Meta: map[string]any{basetypes.MetaCallerCallable: owner.ID, basetypes.MetaCallSiteID: "site", basetypes.MetaOccurrenceID: "occurrence"}}
	argument := graph_store.CloneEdge(call)
	argument.From, argument.Kind = input.ID, basetypes.EdgeArgOf
	argument.Meta[basetypes.MetaArgIndex] = 2
	result := graph_store.CloneEdge(call)
	result.From, result.To, result.Kind = target, output.ID, basetypes.EdgeReturnsTo
	result.Meta[basetypes.MetaReturnPosition] = 0
	for _, edge := range []*basetypes.Edge{call, argument, result} {
		require.NoError(t, graph.AddEdgeContext(t.Context(), edge))
	}

	require.NoError(t, materializeConservativeCalls(t.Context(), graph, nil))
	edges, err := graph_store.ReadEdgesByKindStrict(t.Context(), graph, basetypes.EdgeValueFlow)
	require.NoError(t, err)
	var modeled []*basetypes.Edge
	for edge := range edges {
		if edge.From == input.ID && edge.To == output.ID {
			modeled = append(modeled, edge)
		}
	}
	require.Len(t, modeled, 1)
	require.Equal(t, "go.fmt.Sprintf", modeled[0].Meta[basetypes.MetaContentModel])
	require.Equal(t, basetypes.ValueProofVerified, modeled[0].Meta[basetypes.MetaValueProof])
}

func TestAsyncLifecycleOwnsConservativeResult(t *testing.T) {
	fiber := basetypes.ToNode{NodeKind: basetypes.KindType, Name: "fiber", PkgName: "builtins", Language: basetypes.LanguagePHP, SystemLayer: basetypes.SystemLayerStdlib, IsResolved: true}
	method := func(name string) string {
		return basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: name, PkgName: "builtins", TypeName: "fiber", Language: basetypes.LanguagePHP, SystemLayer: basetypes.SystemLayerStdlib, IsResolved: true}.InitToNodeID()
	}
	tests := []struct {
		name   string
		call   *basetypes.Edge
		result *basetypes.Edge
		want   bool
	}{
		{name: "deferred constructor callback", call: &basetypes.Edge{To: fiber.InitToNodeID()}, result: &basetypes.Edge{Meta: map[string]any{basetypes.MetaAsyncCallbackTarget: "closure"}}, want: true},
		{name: "receiver activation", call: &basetypes.Edge{To: method("start")}, result: &basetypes.Edge{}, want: true},
		{name: "final callback return", call: &basetypes.Edge{To: method("getReturn")}, result: &basetypes.Edge{}, want: true},
		{name: "unmodeled call", call: &basetypes.Edge{To: basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "lookup", PkgName: "builtins", TypeName: "fiber", Language: basetypes.LanguagePHP, SystemLayer: basetypes.SystemLayerStdlib, IsResolved: true}.InitToNodeID()}, result: &basetypes.Edge{}, want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			require.Equal(t, test.want, asyncLifecycleOwnsResult(test.call.TargetIdentity(), test.result))
		})
	}
}
