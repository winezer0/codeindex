// Package batchquery provides bounded native node and edge searches.
package batchquery

import (
	"context"
	"path/filepath"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

const defaultLimit = 5000

// EdgeRequest defines persisted-edge filters and pagination.
type EdgeRequest struct {
	Text        string
	Kinds       []basetypes.EdgeKind
	Packages    []string
	WorkspaceID string
	RepoPrefix  string
	ProjectID   string
	ScopeID     string
	Limit       int
	Offset      int
}

// FileNodes returns nodes declared in filePath in stable source order.
func FileNodes(ctx context.Context, reader graph_store.ContextStructuredQueryReader, filePath string) ([]*basetypes.Node, error) {
	if err := validate(ctx, reader); err != nil {
		return nil, err
	}
	canonical := canonicalPath(filePath)
	if canonical == "" {
		return nil, nil
	}
	nodes, err := reader.QueryNodesContext(ctx, graph_store.NodeQuery{FilePaths: []string{canonical}})
	if err != nil {
		return nil, err
	}
	result := make([]*basetypes.Node, 0)
	for _, node := range nodes {
		if node != nil && canonicalPath(node.FilePath) == canonical {
			result = append(result, node)
		}
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].StartLine != result[j].StartLine {
			return result[i].StartLine < result[j].StartLine
		}
		return result[i].ID < result[j].ID
	})
	return result, nil
}

// canonicalPath normalizes graph paths to slash-separated form.
func canonicalPath(value string) string {
	value = strings.TrimSpace(strings.ReplaceAll(value, `\`, "/"))
	if value == "" {
		return ""
	}
	return filepath.ToSlash(filepath.Clean(value))
}

// NodesByKind returns at most limit nodes of kind.
func NodesByKind(ctx context.Context, reader graph_store.ContextStructuredQueryReader, kind basetypes.NodeKind, limit int) ([]*basetypes.Node, error) {
	if err := validate(ctx, reader); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = defaultLimit
	}
	return reader.QueryNodesContext(ctx, graph_store.NodeQuery{Kinds: []string{string(kind)}, Limit: limit})
}

// EdgesByKind returns at most limit persisted edges of kind.
func EdgesByKind(ctx context.Context, reader graph_store.ContextStructuredQueryReader, kind basetypes.EdgeKind, limit int) ([]*basetypes.Edge, error) {
	if err := validate(ctx, reader); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = defaultLimit
	}
	return reader.QueryEdgesContext(ctx, graph_store.EdgeQuery{Kinds: []basetypes.EdgeKind{kind}, Limit: limit})
}

// QueryEdges returns persisted edges matching scope, text, kind, and pagination filters.
func QueryEdges(ctx context.Context, reader graph_store.ContextStructuredQueryReader, request EdgeRequest) ([]*basetypes.Edge, error) {
	if err := validate(ctx, reader); err != nil {
		return nil, err
	}
	if request.Limit <= 0 {
		request.Limit = defaultLimit
	}
	if request.Offset < 0 {
		request.Offset = 0
	}
	return reader.QueryEdgesContext(ctx, graph_store.EdgeQuery{
		Text: request.Text, Kinds: request.Kinds, Packages: request.Packages,
		WorkspaceIDs: optionalValue(request.WorkspaceID), RepoPrefixes: optionalValue(request.RepoPrefix),
		ProjectIDs: optionalValue(request.ProjectID), ScopeIDs: optionalValue(request.ScopeID),
		Limit: request.Limit, Offset: request.Offset,
	})
}

// validate checks the common cancellable reader contract.
func validate(ctx context.Context, reader graph_store.ContextStructuredQueryReader) error {
	if ctx == nil {
		return graph_store.ErrNilContext
	}
	if reader == nil {
		return graph_store.ErrContextReaderUnavailable
	}
	return ctx.Err()
}

// optionalValue wraps a non-empty scalar filter.
func optionalValue(value string) []string {
	if value == "" {
		return nil
	}
	return []string{value}
}
