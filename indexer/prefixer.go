package indexer

import (
	"path/filepath"
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// applyIdentityScope injects indexer scope and atomically rewrites local IDs.
func (idx *Indexer) applyIdentityScope(absRoot, relPath string, result *basetypes.ExtractionResult) ScopeRepairStats {
	if result == nil {
		return ScopeRepairStats{}
	}

	projectID := idx.projectIDForRelPath(relPath)
	repairs := countScopeRepairs(result, idx.prectx.Repo.RepoPrefix, idx.prectx.Repo.WorkspaceID, projectID)
	idMap := idx.rewriteScopedNodes(result.Nodes, projectID)
	idx.rewriteScopedEdges(result.Edges, idMap, projectID)
	idx.rewriteScopedConstValues(result.ConstValues, idMap)
	return repairs
}

func countScopeRepairs(result *basetypes.ExtractionResult, repoPrefix, workspaceID, projectID string) ScopeRepairStats {
	var stats ScopeRepairStats
	for _, node := range result.Nodes {
		if node == nil {
			continue
		}
		if node.RepoPrefix != repoPrefix || node.WorkspaceID != workspaceID || node.ProjectID != projectID || scopeMetaNeedsRepair(node.Meta, repoPrefix, workspaceID, projectID) {
			stats.Nodes++
		}
		if node.FilePath != scopedFilePath(node.FilePath) {
			stats.Paths++
		}
	}
	for _, edge := range result.Edges {
		if edge == nil {
			continue
		}
		if scopeMetaNeedsRepair(edge.Meta, repoPrefix, workspaceID, projectID) || edge.SourceFile != scopedFilePath(edge.SourceFile) {
			stats.Edges++
			if edge.SourceFile != scopedFilePath(edge.SourceFile) {
				stats.Paths++
			}
		}
		if edge.To != "" && !basetypes.IsExternalSource(edge.Source) && basetypes.IsCanonicalUnresolvedTarget(edge.To) {
			toNode := basetypes.ParseToNode(edge.To)
			if toNode.ID != "" && (toNode.RepoPrefix != repoPrefix || toNode.WorkspaceID != workspaceID || toNode.ProjectID != projectID) {
				stats.Targets++
			}
		}
	}
	for _, value := range result.ConstValues {
		if value != nil && value.FilePath != scopedFilePath(value.FilePath) {
			stats.Paths++
		}
	}
	return stats
}

func scopeMetaNeedsRepair(meta map[string]any, repoPrefix, workspaceID, projectID string) bool {
	return metaString(meta, basetypes.MetaRepoPrefix) != repoPrefix ||
		metaString(meta, basetypes.MetaWorkspaceID) != workspaceID ||
		metaString(meta, basetypes.MetaProjectID) != projectID
}

func (idx *Indexer) projectIDForRelPath(relPath string) string {
	ctx := idx.prectx
	if ctx.ProjectIndex == nil {
		return "."
	}
	project, ok := ctx.ProjectIndex.LookupRelPath(relPath)
	if !ok {
		return "."
	}
	if project.ID == "" {
		return "."
	}
	return project.ID
}

func (idx *Indexer) rewriteScopedNodes(nodes []*basetypes.Node, projectID string) map[string]string {
	idMap := make(map[string]string, len(nodes))
	for _, node := range nodes {
		if node == nil {
			continue
		}
		oldID := node.ID
		node.FilePath = scopedFilePath(node.FilePath)
		idx.applyNodeScope(node, projectID)
		node.InitID()
		if oldID != "" {
			idMap[oldID] = node.ID
		}
	}
	return idMap
}

func (idx *Indexer) applyNodeScope(node *basetypes.Node, projectID string) {
	repo := idx.prectx.Repo
	node.RepoPrefix = repo.RepoPrefix
	node.WorkspaceID = repo.WorkspaceID
	node.ProjectID = projectID
	applyScopeMeta(&node.Meta, repo.RepoPrefix, repo.WorkspaceID, projectID)
	if node.TypeName == "" && node.Meta != nil {
		if receiver, ok := node.Meta[basetypes.MetaReceiver].(string); ok {
			node.TypeName = receiver
		}
	}
}

func (idx *Indexer) rewriteScopedEdges(edges []*basetypes.Edge, idMap map[string]string, projectID string) {
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		edge.SourceFile = scopedFilePath(edge.SourceFile)
		if id, ok := idMap[edge.From]; ok {
			edge.From = id
		}
		repo := idx.prectx.Repo
		applyScopeMeta(&edge.Meta, repo.RepoPrefix, repo.WorkspaceID, projectID)
		idx.rewriteScopedEdgeTarget(edge, idMap, projectID)
	}
}

func (idx *Indexer) rewriteScopedEdgeTarget(edge *basetypes.Edge, idMap map[string]string, projectID string) {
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
	repo := idx.prectx.Repo
	if toNode.RepoPrefix == "" {
		toNode.RepoPrefix = repo.RepoPrefix
	}
	if toNode.WorkspaceID == "" {
		toNode.WorkspaceID = repo.WorkspaceID
	}
	toNode.ProjectID = projectID
	edge.To = toNode.InitID()
}

func applyScopeMeta(meta *map[string]any, repoPrefix, workspaceID, projectID string) {
	if projectID == "" {
		projectID = "."
	}
	if *meta == nil {
		*meta = make(map[string]any)
	}
	(*meta)[basetypes.MetaRepoPrefix] = repoPrefix
	(*meta)[basetypes.MetaWorkspaceID] = workspaceID
	if projectID != "" {
		(*meta)[basetypes.MetaProjectID] = projectID
	} else {
		delete(*meta, basetypes.MetaProjectID)
	}
}

func (idx *Indexer) rewriteScopedConstValues(values []*basetypes.ConstValue, idMap map[string]string) {
	for _, value := range values {
		if value == nil {
			continue
		}
		value.FilePath = scopedFilePath(value.FilePath)
		if id, ok := idMap[value.NodeID]; ok {
			value.NodeID = id
		}
	}
}

// scopedFilePath returns a normalized repository-relative path for comparisons.
func scopedFilePath(filePath string) string {
	return strings.TrimPrefix(filepath.ToSlash(filePath), "./")
}
