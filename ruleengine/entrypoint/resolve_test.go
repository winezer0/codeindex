package entrypoint

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

type catalogSource struct {
	nodes                        toolscontract.NodeCatalogResult
	edges                        toolscontract.EdgeCatalogResult
	handlers                     toolscontract.NodeBatchResult
	nodeErr, edgeErr, handlerErr error
	requests                     []any
}

// QueryNodes captures the actual native selector contract.
func (source *catalogSource) QueryNodes(_ context.Context, request toolscontract.NodeCatalogRequest) (toolscontract.NodeCatalogResult, error) {
	source.requests = append(source.requests, request)
	return source.nodes, source.nodeErr
}

// QueryEdges captures one batched exact-target relation query.
func (source *catalogSource) QueryEdges(_ context.Context, request toolscontract.EdgeCatalogRequest) (toolscontract.EdgeCatalogResult, error) {
	source.requests = append(source.requests, request)
	return source.edges, source.edgeErr
}

// GetNodes captures exact handler hydration with snapshot pinning.
func (source *catalogSource) GetNodes(_ context.Context, request toolscontract.NodeBatchRequest) (toolscontract.NodeBatchResult, error) {
	source.requests = append(source.requests, request)
	return source.handlers, source.handlerErr
}

// completeSource supplies detached persisted evidence, including irrelevant relation types.
func completeSource() *catalogSource {
	return &catalogSource{
		nodes: toolscontract.NodeCatalogResult{CatalogPageResult: toolscontract.CatalogPageResult{SnapshotIdentity: "snapshot"}, Nodes: []toolscontract.NodeInfo{{ID: "route", Name: "http::GET::/users/{p1}", Kind: basetypes.KindContract}}},
		edges: toolscontract.EdgeCatalogResult{CatalogPageResult: toolscontract.CatalogPageResult{SnapshotIdentity: "snapshot"}, Edges: []toolscontract.EdgeInfo{
			{From: "handler", To: "route", Kind: basetypes.EdgeProvides, Vias: []string{basetypes.ViaFrameworkEntry}},
			{From: "handler", To: "route", Kind: basetypes.EdgeProvides},
			{From: "unrelated", To: "route", Kind: basetypes.EdgeCalls},
			{From: "handler", To: "other", Kind: basetypes.EdgeProvides},
		}},
		handlers: toolscontract.NodeBatchResult{SnapshotIdentity: "snapshot", Nodes: []toolscontract.NodeInfo{{ID: "handler", Name: "Handle", Kind: basetypes.KindFunction, Language: basetypes.LanguageGo}}},
	}
}

// TestResolveRequestsAndEvidence checks the full production request chain and transient orientation.
func TestResolveRequestsAndEvidence(t *testing.T) {
	source := completeSource()
	scope := toolscontract.CatalogScope{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "project", ScopeID: "scope", Packages: []string{"app"}}
	result, err := Resolve(t.Context(), source, Request{Selector: "/users/:id", Scope: scope, Languages: []string{"GO"}, Limit: 9})
	if err != nil || result.Incomplete {
		t.Fatalf("result=%#v error=%v", result, err)
	}
	wantRequests := []any{
		toolscontract.NodeCatalogRequest{CatalogScope: scope, CatalogPage: toolscontract.CatalogPage{Limit: 9}, Text: "/users/{p1}", Kinds: []basetypes.NodeKind{basetypes.KindContract}},
		toolscontract.EdgeCatalogRequest{CatalogScope: scope, CatalogPage: toolscontract.CatalogPage{Limit: 9, ExpectedSnapshotIdentity: "snapshot"}, ToIDs: []string{"route"}, Kinds: []basetypes.EdgeKind{basetypes.EdgeProvides}},
		toolscontract.NodeBatchRequest{IDs: []string{"handler"}, ExpectedSnapshotIdentity: "snapshot", Scope: toolscontract.ScopeFilter{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "project", ScopeID: "scope"}},
	}
	if !reflect.DeepEqual(source.requests, wantRequests) {
		t.Fatalf("requests=%#v; want %#v", source.requests, wantRequests)
	}
	wantPrefix := source.edges.Edges[0]
	wantPrefix.From, wantPrefix.To, wantPrefix.TraversalDirection = "route", "handler", toolscontract.FlowDirectionReverse
	wantEntries := []Entry{{Source: source.nodes.Nodes[0], Handler: source.handlers.Nodes[0], Prefix: []toolscontract.EdgeInfo{wantPrefix}}}
	if !reflect.DeepEqual(result.Entries, wantEntries) {
		t.Fatalf("entries=%#v; want %#v", result.Entries, wantEntries)
	}
	result.Entries[0].Prefix[0].Vias[0] = "changed"
	if source.edges.Edges[0].From != "handler" || source.edges.Edges[0].Vias[0] != basetypes.ViaFrameworkEntry {
		t.Fatal("derived prefix mutated persisted evidence")
	}
}

// TestIncompleteResolution keeps all valid partial reads and original failures explicit.
func TestIncompleteResolution(t *testing.T) {
	failure := errors.New("backend failure")
	for _, test := range []struct {
		name           string
		change         func(*catalogSource)
		cause          error
		entries, calls int
	}{
		{"source_truncated", func(s *catalogSource) { s.nodes.Truncated = true }, nil, 1, 3},
		{"relations_truncated", func(s *catalogSource) { s.edges.Truncated = true }, nil, 1, 3},
		{"missing_handler", func(s *catalogSource) { s.handlers.MissingIDs = []string{"absent"} }, nil, 1, 3},
		{"source_failure", func(s *catalogSource) { s.nodeErr = failure }, failure, 0, 1},
		{"source_snapshot_missing", func(s *catalogSource) { s.nodes.SnapshotIdentity = "" }, toolscontract.ErrRevisionMismatch, 0, 1},
		{"relation_failure", func(s *catalogSource) { s.edgeErr = failure }, failure, 0, 2},
		{"handler_failure", func(s *catalogSource) { s.handlerErr = failure }, failure, 1, 3},
		{"relation_snapshot", func(s *catalogSource) { s.edges.SnapshotIdentity = "other"; s.edgeErr = failure }, toolscontract.ErrRevisionMismatch, 0, 2},
		{"handler_snapshot", func(s *catalogSource) { s.handlers.SnapshotIdentity = "other" }, toolscontract.ErrRevisionMismatch, 0, 3},
		{"no_selected_truncated", func(s *catalogSource) { s.nodes.Nodes = nil; s.nodes.Truncated = true }, nil, 0, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := completeSource()
			test.change(source)
			result, err := Resolve(t.Context(), source, Request{Selector: "GET"})
			if !result.Incomplete || !errors.Is(err, ErrIncompleteResolution) || (test.cause != nil && !errors.Is(err, test.cause)) || len(result.Entries) != test.entries || len(source.requests) != test.calls {
				t.Fatalf("incomplete=%v entries=%d error=%v calls=%d", result.Incomplete, len(result.Entries), err, len(source.requests))
			}
			if test.name != "source_snapshot_missing" && result.Catalog.SnapshotIdentity != "snapshot" {
				t.Fatal("accepted catalog identity lost")
			}
			var partial *IncompleteResolutionError
			if !errors.As(err, &partial) || !reflect.DeepEqual(partial.Result, result) || partial.Error() == "" {
				t.Fatal("finding-only boundary lost native partial reads")
			}
			if test.name == "relation_snapshot" && result.Relations.SnapshotIdentity != "" {
				t.Fatal("admitted a foreign relation snapshot")
			}
			if test.name == "handler_snapshot" && result.Handlers.SnapshotIdentity != "" {
				t.Fatal("admitted a foreign handler snapshot")
			}
		})
	}
}

// TestResolutionBoundaries exercises every public precondition and complete empty-result case.
func TestResolutionBoundaries(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, test := range []struct {
		name    string
		ctx     context.Context
		source  toolscontract.CatalogService
		request Request
		want    string
	}{
		{"nil_context", nil, completeSource(), Request{Selector: "GET"}, invalidContext},
		{"canceled", ctx, completeSource(), Request{Selector: "GET"}, context.Canceled.Error()},
		{"nil_source", t.Context(), nil, Request{Selector: "GET"}, invalidSource},
		{"ordinary_symbol", t.Context(), completeSource(), Request{Selector: "Read"}, invalidSelector},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := Resolve(test.ctx, test.source, test.request)
			if err == nil || err.Error() != test.want {
				t.Fatalf("error=%v; want %q", err, test.want)
			}
		})
	}
	for _, test := range []struct {
		name      string
		change    func(*catalogSource)
		languages []string
		limit     int
		calls     int
	}{
		{"empty_catalog", func(s *catalogSource) { s.nodes.Nodes = nil }, nil, 0, 1},
		{"diagnostic_node", func(s *catalogSource) { s.nodes.Nodes[0].Name = "http::POST::/users" }, nil, 0, 1},
		{"unused_contract", func(s *catalogSource) { s.edges.Edges = nil }, nil, 0, 2},
		{"other_language", func(*catalogSource) {}, []string{basetypes.LanguageJava}, 100000, 3},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := completeSource()
			test.change(source)
			result, err := Resolve(t.Context(), source, Request{Selector: "GET", Languages: test.languages, Limit: test.limit})
			if err != nil || result.Incomplete || len(result.Entries) != 0 || len(source.requests) != test.calls {
				t.Fatalf("result=%#v error=%v", result, err)
			}
			request := source.requests[0].(toolscontract.NodeCatalogRequest)
			want := defaultLimit
			if test.limit > 0 {
				want = toolscontract.MaxCatalogLimit
			}
			if request.Limit != want {
				t.Fatalf("limit=%d; want %d", request.Limit, want)
			}
		})
	}
}
