package indexer3

import (
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/precontext/projectdetect"
	"github.com/winezer0/parser/basetypes"
)

// applyIdentityScope injects indexer scope and atomically rewrites local IDs.
func (idx *Indexer3) applyIdentityScope(absRoot, relPath string, result *basetypes.ExtractionResult) {
	if result == nil {
		return
	}

	projectID := projectdetect.DetectProjectID(filepath.Join(absRoot, relPath))
	idMap := idx.rewriteScopedNodes(result.Nodes, projectID)
	idx.rewriteScopedEdges(result.Edges, idMap, projectID)
	idx.rewriteScopedConstValues(result.ConstValues, idMap)
}

func (idx *Indexer3) rewriteScopedNodes(nodes []*basetypes.Node, projectID string) map[string]string {
	idMap := make(map[string]string, len(nodes))
	for _, node := range nodes {
		if node == nil {
			continue
		}
		oldID := node.ID
		idx.applyNodeScope(node, projectID)
		node.InitID()
		if oldID != "" {
			idMap[oldID] = node.ID
		}
	}
	return idMap
}

func (idx *Indexer3) applyNodeScope(node *basetypes.Node, projectID string) {
	node.RepoPrefix = idx.repoPrefix
	node.WorkspaceID = idx.workspaceID
	if node.ProjectID == "" {
		node.ProjectID = projectID
	}
	if node.TypeName == "" && node.Meta != nil {
		if receiver, ok := node.Meta[basetypes.MetaReceiver].(string); ok {
			node.TypeName = receiver
		}
	}
}

func (idx *Indexer3) rewriteScopedEdges(edges []*basetypes.Edge, idMap map[string]string, projectID string) {
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		if id, ok := idMap[edge.From]; ok {
			edge.From = id
		}
		idx.rewriteScopedEdgeTarget(edge, idMap, projectID)
	}
}

func (idx *Indexer3) rewriteScopedEdgeTarget(edge *basetypes.Edge, idMap map[string]string, projectID string) {
	if id, ok := idMap[edge.To]; ok {
		edge.To = id
		return
	}
	if edge.To == "" || basetypes.IsExternalSource(edge.Source) {
		return
	}

	toNode := basetypes.ParseToNode(edge.To)
	if toNode.ID == "" {
		return
	}
	if toNode.RepoPrefix == "" {
		toNode.RepoPrefix = idx.repoPrefix
	}
	if toNode.WorkspaceID == "" {
		toNode.WorkspaceID = idx.workspaceID
	}
	if toNode.ProjectID == "" {
		toNode.ProjectID = projectID
	}
	edge.To = toNode.InitID()
}

func (idx *Indexer3) rewriteScopedConstValues(values []*basetypes.ConstValue, idMap map[string]string) {
	for _, value := range values {
		if value == nil {
			continue
		}
		if id, ok := idMap[value.NodeID]; ok {
			value.NodeID = id
		}
	}
}

// scopedFilePath returns a normalized repository-relative path for comparisons.
func scopedFilePath(filePath string) string {
	return strings.TrimPrefix(filepath.ToSlash(filePath), "./")
}
