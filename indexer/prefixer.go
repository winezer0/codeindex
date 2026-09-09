package indexer

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/codeindex/indexer/buildidentity"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/languages/langutils/callable"
)

// applyIdentityScope injects indexer scope and atomically rewrites local IDs.
func (idx *Indexer) applyIdentityScope(absRoot, relPath string, result *basetypes.ExtractionResult) (ScopeRepairStats, error) {
	repairs, _, err := idx.applyIdentityScopeWithResolutionsContext(context.Background(), absRoot, relPath, result)
	return repairs, err
}

func (idx *Indexer) applyIdentityScopeWithResolutions(absRoot, relPath string, result *basetypes.ExtractionResult) (ScopeRepairStats, []buildidentity.Resolution, error) {
	return idx.applyIdentityScopeWithResolutionsContext(context.Background(), absRoot, relPath, result)
}

func (idx *Indexer) applyIdentityScopeWithResolutionsContext(ctx context.Context, absRoot, relPath string, result *basetypes.ExtractionResult) (ScopeRepairStats, []buildidentity.Resolution, error) {
	if result == nil {
		return ScopeRepairStats{}, nil, nil
	}
	projectID := idx.projectIDForRelPath(relPath)
	scopeID, err := idx.scopeIDForProject(projectID)
	if err != nil {
		return ScopeRepairStats{}, nil, err
	}
	repairs := countScopeRepairs(result, idx.prectx.Repo.RepoPrefix, idx.prectx.Repo.WorkspaceID, projectID, scopeID)
	idMap, issues, err := idx.rewriteScopedNodesWithResolutionsContext(ctx, result.Nodes, projectID, scopeID)
	if err != nil {
		return ScopeRepairStats{}, nil, err
	}
	idx.rewriteScopedEdges(result.Edges, idMap, projectID, scopeID)
	for index := range result.PendingDataflowFacts {
		fact := &result.PendingDataflowFacts[index]
		fact.SourceFile = scopedFilePath(fact.SourceFile)
		if id, ok := idMap[fact.SourceKey]; ok {
			fact.SourceKey = id
		} else if fact.SourceKey != "" && !dataflowFactIsExternal(fact) {
			fact.SourceKey = basetypes.RescopeToNodeID(fact.SourceKey, scopeID)
		}
		if id, ok := idMap[fact.TargetID]; ok {
			fact.TargetID = id
		} else if fact.TargetID != "" && !dataflowFactIsExternal(fact) {
			fact.TargetID = basetypes.RescopeToNodeID(fact.TargetID, scopeID)
		}
	}
	idx.rewriteScopedConstValues(result.ConstValues, idMap)
	return repairs, issues, nil
}
func dataflowFactIsExternal(fact *basetypes.DataflowFact) bool {
	return fact != nil && (basetypes.IsExternalModuleClass(fact.TargetModuleClass) || fact.ResolutionState == basetypes.ResolutionExternal || fact.BoundaryKind != basetypes.BoundaryCode)
}
func countScopeRepairs(result *basetypes.ExtractionResult, repoPrefix, workspaceID, projectID, scopeID string) ScopeRepairStats {
	var stats ScopeRepairStats
	for _, node := range result.Nodes {
		if node == nil {
			continue
		}
		if node.RepoPrefix != repoPrefix || node.WorkspaceID != workspaceID || node.ProjectID != projectID || node.ScopeID != scopeID {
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
		if scopeMetaNeedsRepair(edge.Meta, repoPrefix, workspaceID, projectID, scopeID) || edge.SourceFile != scopedFilePath(edge.SourceFile) {
			stats.Edges++
			if edge.SourceFile != scopedFilePath(edge.SourceFile) {
				stats.Paths++
			}
		}
		if edge.To != "" && !basetypes.IsExternalEdge(edge) && repoutils.IsUnresolvedTarget(edge.To) {
			toNode := basetypes.ToNodeFromID(edge.To)
			if toNode.ID != "" && toNode.ScopeID != scopeID {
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
func scopeMetaNeedsRepair(meta map[string]any, repoPrefix, workspaceID, projectID, scopeID string) bool {
	return metaString(meta, basetypes.MetaRepoPrefix) != repoPrefix ||
		metaString(meta, basetypes.MetaWorkspaceID) != workspaceID ||
		metaString(meta, basetypes.MetaScopeID) != scopeID ||
		metaString(meta, basetypes.MetaProjectID) != projectID
}
func (idx *Indexer) scopeIDForProject(projectID string) (string, error) {
	if idx == nil || idx.prectx == nil {
		return "", fmt.Errorf("indexer parser precontext is unavailable")
	}
	value, err := scope.BuildScopeID(idx.prectx.Repo.WorkspaceID, idx.prectx.Repo.RepoPrefix, projectID)
	if err != nil {
		return "", fmt.Errorf("build project scope %q: %w", projectID, err)
	}
	return value, nil
}
func (idx *Indexer) projectIDForRelPath(relPath string) string {
	language, _ := idx.effectiveLanguage(relPath, nil)
	return idx.projectIDForRelPathLanguage(relPath, language)
}
func (idx *Indexer) projectIDForRelPathLanguage(relPath, language string) string {
	ctx := idx.prectx
	// Keep scope assignment identical to parserctx.Build: a language-specific
	// module can override the generic project index (notably nested Go modules).
	if ctx.ModuleIndex != nil && language != "" {
		if module, ok := ctx.ModuleIndex.LookupRelPath(relPath, language); ok && module.ProjectID != "" {
			return module.ProjectID
		}
	}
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
func (idx *Indexer) rewriteScopedNodes(nodes []*basetypes.Node, projectID, scopeID string) (map[string]string, error) {
	idMap, _, err := idx.rewriteScopedNodesWithResolutions(nodes, projectID, scopeID)
	return idMap, err
}

func (idx *Indexer) rewriteScopedNodesWithResolutions(nodes []*basetypes.Node, projectID, scopeID string) (map[string]string, []buildidentity.Resolution, error) {
	return idx.rewriteScopedNodesWithResolutionsContext(context.Background(), nodes, projectID, scopeID)
}

func (idx *Indexer) rewriteScopedNodesWithResolutionsContext(ctx context.Context, nodes []*basetypes.Node, projectID, scopeID string) (map[string]string, []buildidentity.Resolution, error) {
	if idx == nil || idx.prectx == nil {
		return nil, nil, fmt.Errorf("indexer parser precontext is unavailable")
	}
	repo := idx.prectx.Repo
	projectRoot := idx.projectRootForID(projectID)
	identity := IndexContext{WorkspaceID: repo.WorkspaceID, RepoPrefix: repo.RepoPrefix, ProjectID: projectID, ScopeID: scopeID, RepositoryRoot: idx.rootPath, ProjectRoot: projectRoot, BuildIdentityProvider: idx.config.BuildIdentityProvider}
	if err := identity.Validate(); err != nil {
		return nil, nil, err
	}
	prepared := make([]*basetypes.Node, len(nodes))
	idMap := make(map[string]string, len(nodes))
	issues := make([]buildidentity.Resolution, 0, 1)
	for index, node := range nodes {
		if node == nil {
			continue
		}
		oldID := node.ID
		candidate := graph_store.CloneNode(node)
		candidate.FilePath = scopedFilePath(candidate.FilePath)
		resolution, err := idx.applyNodeScope(ctx, candidate, identity)
		if err != nil {
			return nil, nil, err
		}
		if resolution.Status != "" && resolution.Status != buildidentity.ResolutionResolved {
			issues = appendResolutionIssue(issues, resolution)
		}
		for _, issue := range resolution.Issues {
			issues = appendResolutionIssue(issues, buildidentity.Resolution{Status: issue.Status, Message: issue.Message})
		}
		candidate.InitNodeID()
		if candidate.Meta != nil {
			if _, ok := candidate.Meta[basetypes.MetaContractNodeID].(string); ok {
				candidate.Meta[basetypes.MetaContractNodeID] = candidate.ID
			}
		}
		prepared[index] = candidate
		if oldID != "" {
			idMap[oldID] = candidate.ID
		}
	}
	for index, candidate := range prepared {
		if candidate != nil {
			*nodes[index] = *candidate
		}
	}
	return idMap, issues, nil
}

func appendResolutionIssue(issues []buildidentity.Resolution, incoming buildidentity.Resolution) []buildidentity.Resolution {
	for _, issue := range issues {
		if issue.Status == incoming.Status && issue.Message == incoming.Message {
			return issues
		}
	}
	return append(issues, incoming)
}

// projectRootForID returns the Phase 0 root for an exact project identity.
func (idx *Indexer) projectRootForID(projectID string) string {
	if idx != nil && idx.prectx != nil && idx.prectx.ProjectIndex != nil {
		if project, ok := idx.prectx.ProjectIndex.LookupID(projectID); ok && project.Root != "" {
			return project.Root
		}
	}
	if idx == nil {
		return ""
	}
	return idx.rootPath
}
func (idx *Indexer) applyNodeScope(ctx context.Context, node *basetypes.Node, identity IndexContext) (buildidentity.Resolution, error) {
	resolution, err := identity.ApplyNodeResolution(ctx, node)
	if err != nil {
		return buildidentity.Resolution{}, err
	}
	idx.applyFriendProjectAccess(node)
	removeNodeScopeMeta(&node.Meta)
	if node.TypeName == "" && node.Meta != nil {
		if receiver, ok := node.Meta[basetypes.MetaReceiver].(string); ok {
			node.TypeName = receiver
		}
	}
	return resolution, nil
}

// applyFriendProjectAccess stamps canonical project identities from index configuration.
func (idx *Indexer) applyFriendProjectAccess(node *basetypes.Node) {
	if idx == nil || node == nil || len(idx.config.FriendProjects) == 0 {
		return
	}
	friends := idx.config.FriendProjects[node.ProjectID]
	if len(friends) == 0 {
		return
	}
	canonical := make([]string, 0, len(friends))
	seen := make(map[string]struct{}, len(friends))
	for _, projectID := range friends {
		projectID = strings.TrimSpace(projectID)
		if projectID == "" {
			continue
		}
		identity := buildProjectAccessIdentity(node.WorkspaceID, node.RepoPrefix, projectID)
		if _, ok := seen[identity]; ok {
			continue
		}
		seen[identity] = struct{}{}
		canonical = append(canonical, identity)
	}
	if len(canonical) == 0 {
		return
	}
	boundaries := callable.AccessBoundaries(node)
	for index := range boundaries {
		if supportsAccessGrants(boundaries[index]) {
			for _, identity := range canonical {
				boundaries[index].Grants = appendUniqueGrant(boundaries[index].Grants, basetypes.AccessGrant{Identity: identity, Origin: basetypes.AccessGrantOriginConfiguration})
			}
		}
	}
	callable.SetAccessBoundaries(node, boundaries)
	if err := callable.NormalizeAccessBoundaries(node); err != nil {
		node.AccessBoundaryState = basetypes.AccessBoundaryStateIncomplete
	}
}

func appendUniqueGrant(current []basetypes.AccessGrant, incoming basetypes.AccessGrant) []basetypes.AccessGrant {
	for _, grant := range current {
		if grant.Identity == incoming.Identity && grant.Origin == incoming.Origin {
			return current
		}
	}
	return append(current, incoming)
}

func supportsAccessGrants(boundary basetypes.AccessBoundaryFact) bool {
	return boundary.Origin == basetypes.AccessBoundaryOriginDeclaration && boundary.Scope == basetypes.AccessScopeProject
}
func removeNodeScopeMeta(meta *map[string]any) {
	if meta == nil || *meta == nil {
		return
	}
	delete(*meta, basetypes.MetaRepoPrefix)
	delete(*meta, basetypes.MetaWorkspaceID)
	delete(*meta, basetypes.MetaProjectID)
	delete(*meta, basetypes.MetaScopeID)
}
func (idx *Indexer) rewriteScopedEdges(edges []*basetypes.Edge, idMap map[string]string, projectID, scopeID string) {
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		edge.SourceFile = scopedFilePath(edge.SourceFile)
		if id, ok := idMap[edge.From]; ok {
			edge.From = id
		}
		if edge.Meta != nil {
			if contractNodeID, ok := edge.Meta[basetypes.MetaContractNodeID].(string); ok {
				if id, exists := idMap[contractNodeID]; exists {
					edge.Meta[basetypes.MetaContractNodeID] = id
				}
			}
		}
		rewriteCandidateMetadataIDs(edge, idMap)
		repo := idx.prectx.Repo
		applyScopeMeta(&edge.Meta, repo.RepoPrefix, repo.WorkspaceID, projectID, scopeID)
		idx.rewriteScopedEdgeTarget(edge, idMap, projectID, scopeID)
	}
}
func (idx *Indexer) rewriteScopedEdgeTarget(edge *basetypes.Edge, idMap map[string]string, projectID, scopeID string) {
	if id, ok := idMap[edge.To]; ok {
		edge.To = id
		return
	}
	if edge.To == "" || basetypes.IsExternalEdge(edge) {
		return
	}
	toNode := basetypes.ToNodeFromID(edge.To)
	if toNode.ID == "" {
		return
	}
	toNode.ScopeID = scopeID
	edge.To = basetypes.RescopeToNodeID(edge.To, scopeID)
}
func applyScopeMeta(meta *map[string]any, repoPrefix, workspaceID, projectID, scopeID string) {
	if projectID == "" {
		projectID = "."
	}
	if *meta == nil {
		*meta = make(map[string]any)
	}
	(*meta)[basetypes.MetaRepoPrefix] = repoPrefix
	(*meta)[basetypes.MetaWorkspaceID] = workspaceID
	(*meta)[basetypes.MetaScopeID] = scopeID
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
	if normalized, err := scope.NormalizeRepositoryPath(filePath); err == nil {
		return normalized
	}
	return strings.TrimPrefix(filepath.ToSlash(filePath), "./")
}
