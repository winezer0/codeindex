package graphmatch

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/ruleengine/valueendpoint"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

type externalSource struct {
	*preparationSource
	relations     toolscontract.EdgeCatalogResult
	handlers      toolscontract.NodeBatchResult
	edgeRequests  []toolscontract.EdgeCatalogRequest
	batchRequests []toolscontract.NodeBatchRequest
	failure       error
}

// QueryEdges retains exact contract scope and the pinned catalog identity.
func (source *externalSource) QueryEdges(_ context.Context, request toolscontract.EdgeCatalogRequest) (toolscontract.EdgeCatalogResult, error) {
	source.edgeRequests = append(source.edgeRequests, request)
	return source.relations, source.failure
}

// GetNodes records the batch requested for handler materialization.
func (source *externalSource) GetNodes(_ context.Context, request toolscontract.NodeBatchRequest) (toolscontract.NodeBatchResult, error) {
	source.batchRequests = append(source.batchRequests, request)
	return source.handlers, nil
}

// TestExternalPreparationLoss keeps bounded contexts and raw evidence while preserving real failures.
func TestExternalPreparationLoss(t *testing.T) {
	contract := toolscontract.NodeInfo{ID: "contract", Name: "http::GET::/route", Kind: basetypes.KindContract, Package: "app"}
	handler := toolscontract.NodeInfo{ID: "handler", Name: "Handle", Kind: basetypes.KindFunction, Language: basetypes.LanguageGo}
	failure := errors.New("relations failed")
	for _, test := range []struct {
		name          string
		truncated     bool
		scopeLanguage string
		failure       error
		ids           []string
		incomplete    bool
	}{
		{name: "complete", ids: []string{handler.ID}},
		{name: "bounded", truncated: true, ids: []string{handler.ID}, incomplete: true},
		{name: "language_filtered", scopeLanguage: basetypes.LanguagePython, ids: []string{}},
		{name: "backend_failure", failure: failure, ids: []string{""}, incomplete: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := &externalSource{
				preparationSource: &preparationSource{nodes: func(toolscontract.NodeCatalogRequest) (toolscontract.NodeCatalogResult, error) {
					return toolscontract.NodeCatalogResult{CatalogPageResult: toolscontract.CatalogPageResult{SnapshotIdentity: "snapshot"}, Nodes: []toolscontract.NodeInfo{contract}}, nil
				}},
				relations: toolscontract.EdgeCatalogResult{CatalogPageResult: toolscontract.CatalogPageResult{SnapshotIdentity: "snapshot", Truncated: test.truncated, NextOffset: 1}, Edges: []toolscontract.EdgeInfo{{From: handler.ID, To: contract.ID, Kind: basetypes.EdgeProvides}}},
				handlers:  toolscontract.NodeBatchResult{SnapshotIdentity: "snapshot", Nodes: []toolscontract.NodeInfo{handler}}, failure: test.failure,
			}
			scope := toolscontract.ScopeFilter{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "project", ScopeID: "scope", Package: "app", Language: test.scopeLanguage}
			result, err := Prepare(t.Context(), source, Request{Rule: &rule.Rule{Locate: rule.LocateNode, Mode: rule.ModeCF, Sources: []string{"GET"}}, Scope: scope, EndpointLimit: 7})
			if !errors.Is(err, test.failure) || !reflect.DeepEqual(endpointIDs(result.Sources), test.ids) || result.Incomplete != test.incomplete || len(result.External) != 1 {
				t.Fatalf("IDs=%v incomplete=%v error=%v", endpointIDs(result.Sources), result.Incomplete, err)
			}
			query := source.catalog[0]
			if query.WorkspaceID != scope.WorkspaceID || query.RepoPrefix != scope.RepoPrefix || query.ProjectID != scope.ProjectID || query.ScopeID != scope.ScopeID || !reflect.DeepEqual(query.Packages, []string{"app"}) || query.Limit != 7 || source.edgeRequests[0].ExpectedSnapshotIdentity != "snapshot" {
				t.Fatalf("catalog=%#v", query)
			}
			if result.External[0].Result.Relations.Truncated != test.truncated {
				t.Fatal("raw external continuation was dropped")
			}
		})
	}
}

// TestPrepareCancellationBetweenSelectors returns earlier evidence without making a second query.
func TestPrepareCancellationBetweenSelectors(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	source := &preparationSource{resolve: func(query toolscontract.ResolveSymbolCandidatesRequest) (toolscontract.ResolveSymbolCandidatesResult, error) {
		cancel()
		return exactResolution(toolscontract.NodeInfo{ID: query.Query}), nil
	}}
	result, err := Prepare(ctx, source, Request{Rule: &rule.Rule{Locate: rule.LocateNode, Mode: rule.ModeCF, Sources: []string{"first", "second"}}})
	if !errors.Is(err, context.Canceled) || !result.Incomplete || len(source.symbols) != 1 || !reflect.DeepEqual(endpointIDs(result.Sources), []string{"first"}) {
		t.Fatalf("IDs=%v calls=%d error=%v", endpointIDs(result.Sources), len(source.symbols), err)
	}
}

// TestPreparationDiscoveryOptions preserves caller limits instead of replacing them with Rule defaults.
func TestPreparationDiscoveryOptions(t *testing.T) {
	node := toolscontract.NodeInfo{ID: "source", Kind: basetypes.KindFunction, Language: basetypes.LanguageGo}
	source := &preparationSource{resolve: func(toolscontract.ResolveSymbolCandidatesRequest) (toolscontract.ResolveSymbolCandidatesResult, error) {
		return exactResolution(node), nil
	}}
	options := valueendpoint.DiscoveryOptions{Depth: 8, MaxPaths: 9, Confidence: toolscontract.ConfidenceFilter{Origins: []string{basetypes.OriginASTResolved}}}
	result, err := Prepare(t.Context(), source, Request{Rule: &rule.Rule{Locate: rule.LocateNode, Mode: rule.ModeTF, Sources: []string{"source"}, MaxDepth: 3}, Discovery: options})
	if err != nil || !reflect.DeepEqual(endpointIDs(result.Sources), []string{"source"}) || len(source.contexts) != 2 {
		t.Fatalf("IDs=%v contexts=%d error=%v", endpointIDs(result.Sources), len(source.contexts), err)
	}
	query := source.contexts[1]
	if query.Budget.MaxDepth != options.Depth || query.Budget.MaxPaths != options.MaxPaths || !reflect.DeepEqual(query.Confidence, options.Confidence) {
		t.Fatalf("discovery request=%#v", query)
	}
}
