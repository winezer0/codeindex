package codeanchor

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

type catalogSource struct {
	requests []toolscontract.NodeCatalogRequest
	query    func(context.Context, toolscontract.NodeCatalogRequest) (toolscontract.NodeCatalogResult, error)
	call     func(context.Context, toolscontract.EnclosingCallableRangeRequest) (toolscontract.EnclosingCallableResult, error)
}

// QueryNodes records each native page request before applying the test boundary.
func (source *catalogSource) QueryNodes(ctx context.Context, request toolscontract.NodeCatalogRequest) (toolscontract.NodeCatalogResult, error) {
	source.requests = append(source.requests, request)
	if source.query == nil {
		return toolscontract.NodeCatalogResult{}, nil
	}
	return source.query(ctx, request)
}

// FindEnclosingCallableByRange retains the public callable error contract.
func (source *catalogSource) FindEnclosingCallableByRange(ctx context.Context, request toolscontract.EnclosingCallableRangeRequest) (toolscontract.EnclosingCallableResult, error) {
	if source.call == nil {
		return toolscontract.EnclosingCallableResult{}, toolscontract.ErrNodeNotFound
	}
	return source.call(ctx, request)
}

// anchorFact constructs a single eligible catalog fact without external fixture I/O.
func anchorFact(id string) toolscontract.NodeInfo {
	return toolscontract.NodeInfo{ID: id, Kind: basetypes.KindFunction, FilePath: "main.go", StartLine: 2, EndLine: 3}
}

// TestCatalogPinsContinuation verifies native scope, path, bounds and snapshot propagation.
func TestCatalogPinsContinuation(t *testing.T) {
	source := &catalogSource{query: func(_ context.Context, request toolscontract.NodeCatalogRequest) (toolscontract.NodeCatalogResult, error) {
		result := toolscontract.NodeCatalogResult{CatalogPageResult: toolscontract.CatalogPageResult{SnapshotIdentity: "snapshot-a"}, Nodes: []toolscontract.NodeInfo{anchorFact("second")}}
		if request.Offset == 0 {
			result.Nodes = []toolscontract.NodeInfo{anchorFact("first")}
			result.Truncated, result.NextOffset = true, 1
		}
		return result, nil
	}}
	request := ResolveRequest{Range: SourceRange{FilePath: "main.go", StartLine: 2}, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "project", ScopeID: "scope", MaxNodes: 3}
	// The source must supply the same scope as the requested public catalog.
	source.query = scopedCatalogQuery(source.query, request)
	result, err := Resolve(t.Context(), source, request)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := fmt.Sprintf("%v|%s|%v", result.CandidateIDs(), result.Catalog.SnapshotIdentity, result.Catalog.Truncated), "[first second]|snapshot-a|false"; got != want {
		t.Fatalf("result=%s; want=%s", got, want)
	}
	want := []toolscontract.NodeCatalogRequest{
		{CatalogScope: toolscontract.CatalogScope{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "project", ScopeID: "scope"}, CatalogPage: toolscontract.CatalogPage{Limit: 3}, FilePaths: []string{"main.go"}},
		{CatalogScope: toolscontract.CatalogScope{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "project", ScopeID: "scope"}, CatalogPage: toolscontract.CatalogPage{Limit: 2, Offset: 1, ExpectedSnapshotIdentity: "snapshot-a"}, FilePaths: []string{"main.go"}},
	}
	if !reflect.DeepEqual(source.requests, want) {
		t.Fatalf("requests=%#v; want=%#v", source.requests, want)
	}
}

// scopedCatalogQuery supplies exactly the scope selected by the catalog request.
func scopedCatalogQuery(query func(context.Context, toolscontract.NodeCatalogRequest) (toolscontract.NodeCatalogResult, error), scope ResolveRequest) func(context.Context, toolscontract.NodeCatalogRequest) (toolscontract.NodeCatalogResult, error) {
	return func(ctx context.Context, request toolscontract.NodeCatalogRequest) (toolscontract.NodeCatalogResult, error) {
		result, err := query(ctx, request)
		for index := range result.Nodes {
			result.Nodes[index].WorkspaceID, result.Nodes[index].RepoPrefix = scope.WorkspaceID, scope.RepoPrefix
			result.Nodes[index].ProjectID, result.Nodes[index].ScopeID = scope.ProjectID, scope.ScopeID
		}
		return result, err
	}
}

// TestCatalogPartialBoundaries prevents bounded or failed enumeration from claiming complete absence.
func TestCatalogPartialBoundaries(t *testing.T) {
	backend := errors.New("backend failed")
	for _, test := range []struct {
		name         string
		first        toolscontract.NodeCatalogResult
		second       toolscontract.NodeCatalogResult
		firstErr     error
		secondErr    error
		maximum      int
		wantError    error
		wantIDs      []string
		wantSnapshot string
	}{
		{name: "budget", first: toolscontract.NodeCatalogResult{CatalogPageResult: toolscontract.CatalogPageResult{SnapshotIdentity: "a", Truncated: true, NextOffset: 1}, Nodes: []toolscontract.NodeInfo{anchorFact("a")}}, maximum: 1, wantError: ErrIncompleteCatalog, wantIDs: []string{"a"}, wantSnapshot: "a"},
		{name: "no_progress", first: toolscontract.NodeCatalogResult{CatalogPageResult: toolscontract.CatalogPageResult{SnapshotIdentity: "a", Truncated: true}, Nodes: []toolscontract.NodeInfo{anchorFact("a")}}, wantError: ErrIncompleteCatalog, wantIDs: []string{"a"}, wantSnapshot: "a"},
		{name: "empty_page", first: toolscontract.NodeCatalogResult{CatalogPageResult: toolscontract.CatalogPageResult{SnapshotIdentity: "a", Truncated: true, NextOffset: 1}}, wantError: ErrIncompleteCatalog, wantIDs: []string{}, wantSnapshot: "a"},
		{name: "missing_snapshot", first: toolscontract.NodeCatalogResult{CatalogPageResult: toolscontract.CatalogPageResult{Truncated: true, NextOffset: 1}, Nodes: []toolscontract.NodeInfo{anchorFact("a")}}, wantError: ErrIncompleteCatalog, wantIDs: []string{"a"}},
		{name: "oversized_page", first: toolscontract.NodeCatalogResult{CatalogPageResult: toolscontract.CatalogPageResult{SnapshotIdentity: "a"}, Nodes: []toolscontract.NodeInfo{anchorFact("a"), anchorFact("b")}}, maximum: 1, wantError: ErrIncompleteCatalog, wantIDs: []string{"a"}, wantSnapshot: "a"},
		{name: "first_backend_error", first: toolscontract.NodeCatalogResult{CatalogPageResult: toolscontract.CatalogPageResult{SnapshotIdentity: "a"}, Nodes: []toolscontract.NodeInfo{anchorFact("a")}}, firstErr: backend, wantError: backend, wantIDs: []string{"a"}, wantSnapshot: "a"},
		{name: "snapshot_changed", first: toolscontract.NodeCatalogResult{CatalogPageResult: toolscontract.CatalogPageResult{SnapshotIdentity: "a", Truncated: true, NextOffset: 1}, Nodes: []toolscontract.NodeInfo{anchorFact("a")}}, second: toolscontract.NodeCatalogResult{CatalogPageResult: toolscontract.CatalogPageResult{SnapshotIdentity: "b"}, Nodes: []toolscontract.NodeInfo{anchorFact("b")}}, wantError: toolscontract.ErrRevisionMismatch, wantIDs: []string{"a"}, wantSnapshot: "a"},
		{name: "snapshot_changed_with_error", first: toolscontract.NodeCatalogResult{CatalogPageResult: toolscontract.CatalogPageResult{SnapshotIdentity: "a", Truncated: true, NextOffset: 1}, Nodes: []toolscontract.NodeInfo{anchorFact("a")}}, second: toolscontract.NodeCatalogResult{CatalogPageResult: toolscontract.CatalogPageResult{SnapshotIdentity: "b"}, Nodes: []toolscontract.NodeInfo{anchorFact("b")}}, secondErr: backend, wantError: toolscontract.ErrRevisionMismatch, wantIDs: []string{"a"}, wantSnapshot: "a"},
		{name: "continuation_backend_error", first: toolscontract.NodeCatalogResult{CatalogPageResult: toolscontract.CatalogPageResult{SnapshotIdentity: "a", Truncated: true, NextOffset: 1}, Nodes: []toolscontract.NodeInfo{anchorFact("a")}}, secondErr: backend, wantError: backend, wantIDs: []string{"a"}, wantSnapshot: "a"},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := &catalogSource{query: func(_ context.Context, request toolscontract.NodeCatalogRequest) (toolscontract.NodeCatalogResult, error) {
				if request.Offset == 0 {
					return test.first, test.firstErr
				}
				return test.second, test.secondErr
			}}
			result, err := Resolve(t.Context(), source, ResolveRequest{Range: SourceRange{FilePath: "main.go", StartLine: 2}, MaxNodes: test.maximum})
			if !errors.Is(err, test.wantError) || !reflect.DeepEqual(result.CandidateIDs(), test.wantIDs) || result.Catalog.SnapshotIdentity != test.wantSnapshot || result.Status != "" || !reflect.DeepEqual(result.GapCodes, []string{GapCatalogIncomplete}) {
				t.Fatalf("result=%#v; error=%v", result, err)
			}
			if test.secondErr != nil && !errors.Is(err, test.secondErr) {
				t.Fatalf("backend cause lost: %v", err)
			}
		})
	}
}

// TestResolvePreconditionsAndCancellation exercises all public early exits without graph I/O.
func TestResolvePreconditionsAndCancellation(t *testing.T) {
	source := &catalogSource{}
	if _, err := Resolve(nil, source, ResolveRequest{}); err == nil || err.Error() != contextRequired {
		t.Fatalf("error=%v", err)
	}
	if _, err := Resolve(t.Context(), nil, ResolveRequest{}); err == nil || err.Error() != sourceRequired {
		t.Fatalf("error=%v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Resolve(ctx, source, ResolveRequest{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("error=%v", err)
	}
	result, err := Resolve(t.Context(), source, ResolveRequest{})
	if err != nil || result.Status != StatusCodeOnly || len(source.requests) != 0 {
		t.Fatalf("result=%#v; requests=%v; error=%v", result, source.requests, err)
	}
	ctx, cancel = context.WithCancel(t.Context())
	source.query = func(context.Context, toolscontract.NodeCatalogRequest) (toolscontract.NodeCatalogResult, error) {
		cancel()
		return toolscontract.NodeCatalogResult{CatalogPageResult: toolscontract.CatalogPageResult{SnapshotIdentity: "a", Truncated: true, NextOffset: 1}, Nodes: []toolscontract.NodeInfo{anchorFact("a")}}, nil
	}
	result, err = Resolve(ctx, source, ResolveRequest{Range: SourceRange{FilePath: "main.go", StartLine: 2}})
	if !errors.Is(err, context.Canceled) || !reflect.DeepEqual(result.CandidateIDs(), []string{"a"}) || result.Catalog.SnapshotIdentity != "a" {
		t.Fatalf("result=%#v; error=%v", result, err)
	}
}
