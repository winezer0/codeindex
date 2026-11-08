package codegraph

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/pkg/textsearch"
	"github.com/winezer0/codeindex/ruleengine/codeanchor"
	"github.com/winezer0/codeindex/ruleengine/codematch"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

type codeSource struct {
	identity       string
	identityErr    error
	catalogErr     error
	contextErr     error
	queryErr       error
	foreignCatalog bool
	emptyCatalog   bool
	truncated      bool
	paths          int
	neighborhoods  int
	contexts       int
}

// SnapshotIdentity returns the identity of the one test lease.
func (source *codeSource) SnapshotIdentity(context.Context) (string, error) {
	return source.identity, source.identityErr
}

// QueryNodes materializes exact range nodes and the actual catalog snapshot.
func (source *codeSource) QueryNodes(_ context.Context, request toolscontract.NodeCatalogRequest) (toolscontract.NodeCatalogResult, error) {
	id := "source"
	if request.FilePaths[0] == "sink.go" {
		id = "sink"
	}
	result := toolscontract.NodeCatalogResult{CatalogPageResult: toolscontract.CatalogPageResult{SnapshotIdentity: source.identity, Truncated: source.truncated}, Nodes: []toolscontract.NodeInfo{{ID: id, Name: id, Kind: basetypes.KindFunction, FilePath: request.FilePaths[0], StartLine: 1, EndLine: 1}}}
	if source.foreignCatalog {
		result.SnapshotIdentity = "foreign"
	}
	if source.emptyCatalog {
		result.Nodes = nil
	}
	return result, source.catalogErr
}

// FindEnclosingCallableByRange preserves a complete absence without inventing an owner.
func (*codeSource) FindEnclosingCallableByRange(context.Context, toolscontract.EnclosingCallableRangeRequest) (toolscontract.EnclosingCallableResult, error) {
	return toolscontract.EnclosingCallableResult{}, toolscontract.ErrNodeNotFound
}

// QueryGraphContext exposes deterministic root slots without adding another traversal algorithm.
func (source *codeSource) QueryGraphContext(_ context.Context, request toolscontract.GraphContextRequest) (toolscontract.GraphContextResult, error) {
	source.contexts++
	return toolscontract.GraphContextResult{Edges: []toolscontract.EdgeInfo{
		{From: request.RootID, To: "return", Kind: basetypes.EdgeReturnsTo, HasReturnPosition: true, ReturnPosition: 0},
		{From: "argument", To: request.RootID, Kind: basetypes.EdgeArgOf, HasArgIndex: true, ArgIndex: 1},
	}}, source.contextErr
}

// QueryFlowPaths verifies that each occurrence pair retains its exact endpoint identities and snapshot.
func (source *codeSource) QueryFlowPaths(_ context.Context, request toolscontract.FlowPathRequest) (toolscontract.FlowPathResult, error) {
	source.paths++
	if !reflect.DeepEqual(request.SourceIDs, []string{"source"}) || !reflect.DeepEqual(request.TargetIDs, []string{"sink"}) || request.ExpectedSnapshotIdentity != source.identity {
		panic("occurrence pair was merged or lost its snapshot")
	}
	return toolscontract.FlowPathResult{FlowEvidence: codeEvidence(source.identity)}, source.queryErr
}

// QueryFlowNeighborhood returns natural source-to-target order for either search direction.
func (source *codeSource) QueryFlowNeighborhood(_ context.Context, request toolscontract.FlowNeighborhoodRequest) (toolscontract.FlowNeighborhoodResult, error) {
	source.neighborhoods++
	return toolscontract.FlowNeighborhoodResult{FlowEvidence: codeEvidence(source.identity), Direction: request.Direction}, source.queryErr
}

// GetNodes must not run when native paths already materialize all required nodes.
func (*codeSource) GetNodes(context.Context, toolscontract.NodeBatchRequest) (toolscontract.NodeBatchResult, error) {
	panic("unnecessary node reread")
}

// codeEvidence contains detached evidence already supplied by the native flow query.
func codeEvidence(identity string) toolscontract.FlowEvidence {
	return toolscontract.FlowEvidence{SnapshotIdentity: identity, Nodes: []toolscontract.NodeInfo{{ID: "source"}, {ID: "sink"}}, Paths: []toolscontract.GraphPath{{ID: "path", NodeIDs: []string{"source", "sink"}, Edges: []toolscontract.EdgeInfo{{From: "source", To: "sink"}}}}}
}

// codeRequest keeps two source occurrences distinct even though they resolve to the same graph node.
func codeRequest() ExecuteRequest {
	return ExecuteRequest{Request: Request{Rule: &rule.Rule{Locate: rule.LocateCode, Mode: rule.ModeCF}, Matches: []codematch.Match{
		{Role: rule.EndpointSource, Text: textsearch.Match{FilePath: "source.go", StartLine: 1, EndLine: 1}},
		{Role: rule.EndpointSource, Text: textsearch.Match{FilePath: "source.go", StartLine: 1, EndLine: 1}},
		{Role: rule.EndpointSink, Text: textsearch.Match{FilePath: "sink.go", StartLine: 1, EndLine: 1}},
	}}}
}

// TestExecuteOccurrences verifies independent queries, per-occurrence bindings and source-only fallbacks.
func TestExecuteOccurrences(t *testing.T) {
	for _, name := range []string{"pair", "taint", "source", "sink", "code_only", "filtered", "query_failure", "foreign_expected"} {
		t.Run(name, func(t *testing.T) {
			source := &codeSource{identity: "snapshot"}
			request := codeRequest()
			wantPaths, wantNeighborhoods, wantFlows, wantErr := 2, 0, 2, false
			switch name {
			case "taint":
				request.Rule.Mode = rule.ModeTF
			case "source":
				request.Matches = request.Matches[:2]
				wantPaths, wantNeighborhoods = 0, 2
			case "sink":
				request.Matches = request.Matches[2:]
				wantPaths, wantNeighborhoods, wantFlows = 0, 1, 1
			case "code_only":
				source.emptyCatalog = true
				wantPaths, wantFlows = 0, 0
			case "filtered":
				request.Rule.SourceFilters = &rule.EndpointFilters{Kinds: []string{string(basetypes.KindLocal)}}
				wantPaths, wantNeighborhoods, wantFlows = 0, 1, 1
			case "query_failure":
				source.queryErr = errors.New("query failure")
				wantPaths, wantFlows, wantErr = 1, 1, true
			case "foreign_expected":
				request.Options.ExpectedSnapshotIdentity = "foreign"
				wantPaths, wantFlows, wantErr = 0, 0, true
			}
			result, err := Execute(t.Context(), source, request)
			if (err != nil) != wantErr || source.paths != wantPaths || source.neighborhoods != wantNeighborhoods || len(result.Flows) != wantFlows || result.Incomplete != wantErr || len(result.Prepared.Occurrences) != len(request.Matches) {
				t.Fatalf("calls=%d/%d flows=%d incomplete=%v error=%v", source.paths, source.neighborhoods, len(result.Flows), result.Incomplete, err)
			}
			if name == "pair" && (result.Prepared.Sources[0].MatchIndex != 0 || result.Prepared.Sources[1].MatchIndex != 1 || result.Flows[0].SourceIndex != 0 || result.Flows[1].SourceIndex != 1 || len(result.Flows[1].Candidates.Items) != 1) {
				t.Fatal("independent occurrence identity lost")
			}
			if name == "source" && (result.Flows[0].SourceIndex != 0 || result.Flows[0].SinkIndex != -1) || name == "sink" && (result.Flows[0].SourceIndex != -1 || result.Flows[0].SinkIndex != 0) {
				t.Fatal("one-sided occurrence identity lost")
			}
		})
	}
}

// TestPrepareFailures retains processed and unprocessed text positions on every preparation failure.
func TestPrepareFailures(t *testing.T) {
	failure := errors.New("backend failure")
	for _, name := range []string{"nil_context", "canceled", "nil_source", "nil_rule", "mode", "locate", "identity", "identity_error", "catalog_error", "foreign_catalog", "context_error", "truncated"} {
		t.Run(name, func(t *testing.T) {
			request := codeRequest()
			source := &codeSource{identity: "snapshot"}
			var port Source = source
			ctx := t.Context()
			switch name {
			case "nil_context":
				ctx = nil
			case "canceled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			case "nil_source":
				port = nil
			case "nil_rule":
				request.Rule = nil
			case "mode":
				request.Rule.Mode = rule.ModeNone
			case "locate":
				request.Rule.Locate = rule.LocateNode
			case "identity":
				source.identity = ""
			case "identity_error":
				source.identityErr = failure
			case "catalog_error":
				source.catalogErr = failure
			case "foreign_catalog":
				source.foreignCatalog = true
			case "context_error":
				source.contextErr = failure
			case "truncated":
				source.truncated = true
			}
			result, err := Prepare(ctx, port, request.Request)
			if err == nil || !result.Incomplete || len(result.Occurrences) != 3 || result.Occurrences[1].Processed {
				t.Fatalf("prepared=%+v error=%v", result, err)
			}
			if name == "context_error" && (len(result.Occurrences[0].Bindings) != 1 || !errors.Is(err, failure)) {
				t.Fatal("partial binding or native error lost")
			}
		})
	}
	if result, err := Execute(nil, nil, codeRequest()); err == nil || !result.Incomplete {
		t.Fatal("execution accepted missing preparation boundary")
	}
}

// TestEffectiveNode keeps precise value carriers separate from traversal owners and missing bindings.
func TestEffectiveNode(t *testing.T) {
	value, callable := &toolscontract.NodeInfo{ID: "value"}, &toolscontract.NodeInfo{ID: "function"}
	for _, test := range []struct {
		name      string
		candidate codeanchor.Candidate
		binding   codeanchor.Binding
		mode      rule.RuleMode
		want      *toolscontract.NodeInfo
	}{
		{"carrier", codeanchor.Candidate{MatchedNode: value, CallableNode: callable}, codeanchor.Binding{CarrierNodeID: "value"}, rule.ModeTF, value},
		{"callable", codeanchor.Candidate{MatchedNode: value, CallableNode: callable}, codeanchor.Binding{TraversalNodeID: "function"}, rule.ModeCF, callable},
		{"matched_callable", codeanchor.Candidate{MatchedNode: callable}, codeanchor.Binding{TraversalNodeID: "function"}, rule.ModeCF, callable},
		{"unbound", codeanchor.Candidate{MatchedNode: value}, codeanchor.Binding{}, rule.ModeCF, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := effectiveNode(test.candidate, test.binding, test.mode); got != test.want {
				t.Fatalf("node=%v want=%v", got, test.want)
			}
		})
	}
}
