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
	Kinds       []string
	Packages    []string
	WorkspaceID string
	RepoPrefix  string
	ProjectID   string
	ScopeID     string
	Limit       int
	Offset      int
}

// FileNodes returns nodes declared in filePath in stable source order.
func FileNodes(ctx context.Context, reader graph_store.ContextQueryReader, filePath string) ([]*basetypes.Node, error) {
	if err := validate(ctx, reader); err != nil {
		return nil, err
	}
	canonical := canonicalPath(filePath)
	if canonical == "" {
		return nil, nil
	}
	nodes, err := reader.AllNodesContext(ctx)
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
func NodesByKind(ctx context.Context, reader graph_store.ContextQueryReader, kind basetypes.NodeKind, limit int) ([]*basetypes.Node, error) {
	if err := validate(ctx, reader); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = defaultLimit
	}
	nodes, err := reader.AllNodesContext(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]*basetypes.Node, 0, min(limit, len(nodes)))
	for _, node := range nodes {
		if node != nil && node.Kind == kind {
			result = append(result, node)
			if len(result) >= limit {
				break
			}
		}
	}
	return result, nil
}

// EdgesByKind returns at most limit persisted edges of kind.
func EdgesByKind(ctx context.Context, reader graph_store.ContextQueryReader, kind basetypes.EdgeKind, limit int) ([]*basetypes.Edge, error) {
	if err := validate(ctx, reader); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = defaultLimit
	}
	edges, err := reader.AllEdgesContext(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]*basetypes.Edge, 0, min(limit, len(edges)))
	for _, edge := range edges {
		if edge != nil && edge.Kind == kind {
			result = append(result, edge)
			if len(result) >= limit {
				break
			}
		}
	}
	return result, nil
}

// QueryEdges returns persisted edges matching scope, text, kind, and pagination filters.
func QueryEdges(ctx context.Context, reader graph_store.ContextQueryReader, request EdgeRequest) ([]*basetypes.Edge, error) {
	if err := validate(ctx, reader); err != nil {
		return nil, err
	}
	if request.Limit <= 0 {
		request.Limit = defaultLimit
	}
	if request.Offset < 0 {
		request.Offset = 0
	}
	nodes, err := reader.AllNodesContext(ctx)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]*basetypes.Node, len(nodes))
	for _, node := range nodes {
		if node != nil {
			byID[node.ID] = node
		}
	}
	edges, err := reader.AllEdgesContext(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]*basetypes.Edge, 0, min(request.Limit, len(edges)))
	matched := 0
	for _, edge := range edges {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		from, to := byID[edge.From], byID[edge.To]
		if from == nil || !nodeMatches(from, request) || (to != nil && !nodeMatches(to, request)) || !edgeMatches(edge, request) {
			continue
		}
		if matched < request.Offset {
			matched++
			continue
		}
		if len(result) >= request.Limit {
			break
		}
		result, matched = append(result, edge), matched+1
	}
	return result, nil
}

// validate checks the common cancellable reader contract.
func validate(ctx context.Context, reader graph_store.ContextQueryReader) error {
	if ctx == nil {
		return graph_store.ErrNilContext
	}
	if reader == nil {
		return graph_store.ErrContextReaderUnavailable
	}
	return ctx.Err()
}

// edgeMatches applies edge-local filters.
func edgeMatches(edge *basetypes.Edge, request EdgeRequest) bool {
	if edge == nil {
		return false
	}
	if len(request.Kinds) > 0 {
		matched := false
		for _, kind := range request.Kinds {
			if strings.EqualFold(string(edge.Kind), strings.TrimSpace(kind)) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	text := strings.ToLower(strings.TrimSpace(request.Text))
	return text == "" || strings.Contains(strings.ToLower(string(edge.Kind)+" "+edge.From+" "+edge.To+" "+edge.SourceFile+" "+edge.Alias), text)
}

// nodeMatches applies endpoint scope and package filters.
func nodeMatches(node *basetypes.Node, request EdgeRequest) bool {
	if node == nil || request.WorkspaceID != "" && node.WorkspaceID != request.WorkspaceID ||
		request.RepoPrefix != "" && node.RepoPrefix != request.RepoPrefix ||
		request.ProjectID != "" && node.ProjectID != request.ProjectID ||
		request.ScopeID != "" && node.ScopeID != request.ScopeID {
		return false
	}
	if len(request.Packages) == 0 {
		return true
	}
	haystack := strings.ToLower(node.PkgName + " " + node.QualName)
	for _, pkg := range request.Packages {
		if strings.Contains(haystack, strings.ToLower(strings.TrimSpace(pkg))) {
			return true
		}
	}
	return false
}
