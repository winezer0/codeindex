package pathmatch

import (
	"context"
	"errors"
	"reflect"
	"testing"

	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/ruleengine/valueendpoint"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

type querySource struct {
	pairs         []toolscontract.FlowPathRequest
	neighborhoods []toolscontract.FlowNeighborhoodRequest
	pair          toolscontract.FlowPathResult
	neighborhood  toolscontract.FlowNeighborhoodResult
	failure       error
}

// TestShiftedSinkOriginsReachBothQueries shares endpoint policy with the workbench.
func TestShiftedSinkOriginsReachBothQueries(t *testing.T) {
	endpoints := []Endpoint{{Endpoint: valueendpoint.Endpoint{ID: "Write", RootID: "Output"}}}
	pair, err := CompilePair(PairRequest{Rule: &rule.Rule{Mode: rule.ModeTF}, Sinks: endpoints})
	if err != nil {
		t.Fatal(err)
	}
	neighborhood, err := CompileNeighborhood(NeighborhoodRequest{Rule: &rule.Rule{Mode: rule.ModeTF}, Endpoints: endpoints})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{"Write": {"Output"}}
	if !reflect.DeepEqual(pair.TargetOrigins, want) || !reflect.DeepEqual(neighborhood.TargetOrigins, want) {
		t.Fatalf("lost original sink: pair=%v neighborhood=%v", pair.TargetOrigins, neighborhood.TargetOrigins)
	}
}

// QueryFlowPaths records the exact compiled public request and returns partial native evidence.
func (source *querySource) QueryFlowPaths(_ context.Context, request toolscontract.FlowPathRequest) (toolscontract.FlowPathResult, error) {
	source.pairs = append(source.pairs, request)
	return source.pair, source.failure
}

// QueryFlowNeighborhood preserves the native root result and original error.
func (source *querySource) QueryFlowNeighborhood(_ context.Context, request toolscontract.FlowNeighborhoodRequest) (toolscontract.FlowNeighborhoodResult, error) {
	source.neighborhoods = append(source.neighborhoods, request)
	return source.neighborhood, source.failure
}

// testEndpoint creates isolated slot contexts without source-file fixtures.
func testEndpoint(id string, returns, args []int) Endpoint {
	return Endpoint{Endpoint: valueendpoint.Endpoint{ID: id, ReturnIndexes: returns, ArgumentIndexes: args}}
}

// TestCompilePairPreservesIdentityAndSlots checks full policy propagation and detached slot unions.
func TestCompilePairPreservesIdentityAndSlots(t *testing.T) {
	current := &rule.Rule{Mode: rule.ModeTF, MaxDepth: 7, EdgeFilters: &rule.EdgeFilters{Kinds: []string{string(basetypes.EdgeArgOf)}, Origins: []string{basetypes.OriginASTResolved}}}
	request := PairRequest{Rule: current, Sources: []Endpoint{testEndpoint("source", []int{1, 0}, nil), testEndpoint("source", []int{2, 1}, nil), testEndpoint("", []int{3}, nil)}, Sinks: []Endpoint{testEndpoint("sink", nil, []int{2, 1}), testEndpoint("sink", nil, []int{3}), testEndpoint(" ", nil, []int{9})}, Options: toolscontract.FlowQueryOptions{
		Profile: basetypes.FlowCall, MaxDepth: 20, Limit: 5, MaxNodes: 42, ScanBudget: 43, MaxStates: 44, MaxFanout: 45, MaxCandidateBranches: 46, MaxNodeOccurrences: 3,
		WorkspaceID: "w", RepoPrefix: "r", ProjectID: "p", ScopeID: "s", Package: "pkg", Language: basetypes.LanguageGo, Packages: []string{"a"}, Languages: []string{basetypes.LanguageGo}, NodeKinds: []basetypes.NodeKind{basetypes.KindFunction},
		ExpectedRevision: "revision", ExpectedSnapshotIdentity: "snapshot", IncludeEvidenceEdges: true, RouteHandlersProjection: string(querypolicy.ProjectionEnabled), MethodDispatchProjection: string(querypolicy.ProjectionDisabled),
		TraversalBoundary:   toolscontract.TraversalBoundaryFilter{ExternalModules: string(querypolicy.BoundaryDeny)},
		SourceReturnIndexes: map[string][]int{"source": {4}}, TargetArgIndexes: map[string][]int{"sink": {4}},
	}}
	got, err := CompilePair(request)
	if err != nil {
		t.Fatal(err)
	}
	wantOptions := request.Options
	wantOptions.Profile = basetypes.FlowTaint
	wantOptions.MaxDepth = 7
	wantOptions.IncludePotentialCandidates = true
	wantOptions.IncludeDynamicCandidates = true
	wantOptions.EdgeKinds = []basetypes.EdgeKind{basetypes.EdgeArgOf}
	wantOptions.Confidence = toolscontract.ConfidenceFilter{Origins: []string{basetypes.OriginASTResolved}, States: []string{string(querypolicy.StateResolved), string(querypolicy.StatePotential)}}
	wantOptions.SourceReturnIndexes = map[string][]int{"source": {0, 1, 2, 4}}
	wantOptions.TargetArgIndexes = map[string][]int{"sink": {1, 2, 3, 4}}
	want := toolscontract.FlowPathRequest{FlowQueryOptions: wantOptions, SourceIDs: []string{"source"}, TargetIDs: []string{"sink"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("request=%#v; want=%#v", got, want)
	}
	got.SourceReturnIndexes["source"][0] = 90
	got.TargetArgIndexes["sink"][0] = 90
	got.Confidence.Origins[0] = "changed"
	got.Packages[0] = "changed"
	got.Languages[0] = "changed"
	got.NodeKinds[0] = basetypes.KindFile
	if request.Options.SourceReturnIndexes["source"][0] != 4 || request.Sources[0].ReturnIndexes[0] != 1 || request.Options.TargetArgIndexes["sink"][0] != 4 || current.EdgeFilters.Origins[0] != basetypes.OriginASTResolved || request.Options.Packages[0] != "a" || request.Options.Languages[0] != basetypes.LanguageGo || request.Options.NodeKinds[0] != basetypes.KindFunction {
		t.Fatal("compiled request aliases caller data")
	}
}

// TestCompileNeighborhoodDirections does not synthesize the absent endpoint or discard configured options.
func TestCompileNeighborhoodDirections(t *testing.T) {
	for _, sourceSide := range []bool{true, false} {
		t.Run(map[bool]string{true: "source", false: "sink"}[sourceSide], func(t *testing.T) {
			input := NeighborhoodRequest{Rule: &rule.Rule{Mode: rule.ModeCF}, SourceSide: sourceSide, Endpoints: []Endpoint{testEndpoint("root", []int{0}, []int{1})}, Options: toolscontract.FlowQueryOptions{MaxDepth: 501, Confidence: toolscontract.ConfidenceFilter{Origins: []string{basetypes.OriginASTResolved}}, EdgeKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}}}
			got, err := CompileNeighborhood(input)
			if err != nil {
				t.Fatal(err)
			}
			want := toolscontract.FlowNeighborhoodRequest{RootIDs: []string{"root"}, Direction: toolscontract.FlowDirectionReverse, FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall, MaxDepth: MaxFlowDepth, IncludePotentialCandidates: true, IncludeDynamicCandidates: true, Confidence: toolscontract.ConfidenceFilter{Origins: []string{basetypes.OriginASTResolved}, States: []string{string(querypolicy.StateResolved), string(querypolicy.StatePotential)}}, EdgeKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}, TargetArgIndexes: map[string][]int{"root": {1}}}}
			want.StopAtEntrypoints = !sourceSide
			if sourceSide {
				want.Direction = toolscontract.FlowDirectionForward
				want.SourceReturnIndexes = map[string][]int{"root": {0}}
				want.TargetArgIndexes = nil
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("request=%#v; want=%#v", got, want)
			}
			got.EdgeKinds[0] = basetypes.EdgeArgOf
			if input.Options.EdgeKinds[0] != basetypes.EdgeCalls {
				t.Fatal("edge filter aliases input")
			}
		})
	}
}

// TestQueryErrorsRetainNativeEvidence keeps failures independent of partial pair/root output.
func TestQueryErrorsRetainNativeEvidence(t *testing.T) {
	failure := errors.New("query failed")
	for _, err := range []error{nil, failure} {
		source := &querySource{failure: err, pair: toolscontract.FlowPathResult{FlowEvidence: toolscontract.FlowEvidence{SnapshotIdentity: "snapshot", Truncated: true, TruncationReasons: []string{"max_nodes"}}, Pairs: []toolscontract.FlowPairResult{{SourceID: "a", TargetID: "b", State: toolscontract.FlowPairIncomplete}}}, neighborhood: toolscontract.FlowNeighborhoodResult{FlowEvidence: toolscontract.FlowEvidence{SnapshotIdentity: "snapshot"}, Roots: []toolscontract.FlowRootResult{{RootID: "a", State: toolscontract.FlowRootIncomplete}}}}
		endpoint := testEndpoint("a", nil, nil)
		endpoint.Incomplete = true
		pair, gotErr := QueryPair(t.Context(), source, PairRequest{Rule: &rule.Rule{Mode: rule.ModeCF}, Sources: []Endpoint{endpoint}, Sinks: []Endpoint{testEndpoint("b", nil, nil)}})
		if !errors.Is(gotErr, err) || !reflect.DeepEqual(pair, PairResult{FlowPathResult: source.pair, EndpointsIncomplete: true}) || len(source.pairs) != 1 {
			t.Fatalf("pair=%#v; error=%v", pair, gotErr)
		}
		neighborhood, gotErr := QueryNeighborhood(t.Context(), source, NeighborhoodRequest{Rule: &rule.Rule{Mode: rule.ModeTF}, Endpoints: []Endpoint{endpoint}})
		if !errors.Is(gotErr, err) || !reflect.DeepEqual(neighborhood, NeighborhoodResult{FlowNeighborhoodResult: source.neighborhood, EndpointsIncomplete: true}) || len(source.neighborhoods) != 1 {
			t.Fatalf("neighborhood=%#v; error=%v", neighborhood, gotErr)
		}
	}
}

// TestQueryPreconditions avoids backend calls for invalid, canceled or empty selections.
func TestQueryPreconditions(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, test := range []struct {
		name    string
		ctx     context.Context
		source  Source
		current *rule.Rule
		message string
	}{
		{"nil_context", nil, &querySource{}, &rule.Rule{Mode: rule.ModeCF}, contextRequired},
		{"nil_source", t.Context(), nil, &rule.Rule{Mode: rule.ModeCF}, sourceRequired},
		{"canceled", ctx, &querySource{}, &rule.Rule{Mode: rule.ModeCF}, context.Canceled.Error()},
		{"nil_rule", t.Context(), &querySource{}, nil, ruleRequired},
		{"direct_rule", t.Context(), &querySource{}, &rule.Rule{Mode: rule.ModeNone}, unsupportedMode},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := QueryPair(test.ctx, test.source, PairRequest{Rule: test.current})
			if err == nil || err.Error() != test.message {
				t.Fatalf("pair error=%v", err)
			}
			_, err = QueryNeighborhood(test.ctx, test.source, NeighborhoodRequest{Rule: test.current})
			if err == nil || err.Error() != test.message {
				t.Fatalf("neighborhood error=%v", err)
			}
		})
	}
	source := &querySource{}
	endpoint := Endpoint{Incomplete: true}
	pair, err := QueryPair(t.Context(), source, PairRequest{Rule: &rule.Rule{Mode: rule.ModeCF}, Sources: []Endpoint{endpoint}, Sinks: []Endpoint{testEndpoint("sink", nil, nil)}})
	if err != nil || !pair.EndpointsIncomplete || len(source.pairs) != 0 {
		t.Fatalf("pair=%#v; error=%v", pair, err)
	}
	root, err := QueryNeighborhood(t.Context(), source, NeighborhoodRequest{Rule: &rule.Rule{Mode: rule.ModeTF}, Endpoints: []Endpoint{endpoint}})
	if err != nil || !root.EndpointsIncomplete || len(source.neighborhoods) != 0 {
		t.Fatalf("root=%#v; error=%v", root, err)
	}
	if got := EffectiveDepth(0, 7); got != 7 {
		t.Fatalf("depth=%d", got)
	}
}

// TestEffectiveDepth moves all rule/default cap assertions with the authoritative policy.
func TestEffectiveDepth(t *testing.T) {
	for _, test := range []struct {
		name                          string
		ruleDepth, defaultDepth, want int
	}{
		{"rule", 7, 10, 7}, {"default", 0, 10, 10}, {"capped_rule", 501, 10, MaxFlowDepth}, {"capped_default", 0, 501, MaxFlowDepth},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := EffectiveDepth(test.ruleDepth, test.defaultDepth); got != test.want {
				t.Fatalf("depth=%d; want=%d", got, test.want)
			}
		})
	}
}
