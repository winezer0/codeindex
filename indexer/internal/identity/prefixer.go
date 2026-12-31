package identity

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer/buildidentity"
	"github.com/winezer0/codeindex/indexer/internal/graphboundary"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/callable"
)

// RepairStats classifies output normalized at the graph boundary.
type RepairStats struct {
	Nodes   int `json:"nodes,omitempty"`
	Edges   int `json:"edges,omitempty"`
	Targets int `json:"targets,omitempty"`
	Paths   int `json:"paths,omitempty"`
}

// Total returns the total number of repaired graph facts.
func (stats RepairStats) Total() int {
	return stats.Nodes + stats.Edges + stats.Targets + stats.Paths
}

// ApplyOptions configures one repository-scoped identity rewrite.
type ApplyOptions struct {
	RepoPrefix            string
	WorkspaceID           string
	ProjectID             string
	ScopeID               string
	RepositoryRoot        string
	ProjectRoot           string
	BuildIdentityProvider buildidentity.Provider
	FriendProjects        map[string][]string
}

// ApplyIdentityScope assigns canonical identity and rewrites local result references atomically.
func ApplyIdentityScope(ctx context.Context, options ApplyOptions, result *basetypes.ExtractionResult) (RepairStats, []buildidentity.Resolution, error) {
	if result == nil {
		return RepairStats{}, nil, nil
	}
	if err := validateSyntheticTargets(result); err != nil {
		return RepairStats{}, nil, err
	}
	repairs := countScopeRepairs(result, options.RepoPrefix, options.WorkspaceID, options.ProjectID, options.ScopeID)
	idMap, issues, err := RewriteScopedNodes(ctx, result.Nodes, options)
	if err != nil {
		return RepairStats{}, nil, err
	}
	for _, node := range result.Nodes {
		if node != nil {
			rewriteScopedMetadataIDs(node.Meta, idMap)
		}
	}
	rewriteScopedEdges(result.Edges, idMap, options.RepoPrefix, options.WorkspaceID, options.ProjectID, options.ScopeID)
	for index := range result.PendingDataflowFacts {
		fact := &result.PendingDataflowFacts[index]
		fact.SourceFile = ScopedFilePath(fact.SourceFile)
		if id, ok := idMap[fact.AsyncCallbackTarget]; ok {
			fact.AsyncCallbackTarget = id
		} else if fact.AsyncCallbackTarget != "" {
			fact.AsyncCallbackTarget = basetypes.RescopeToNodeID(fact.AsyncCallbackTarget, options.ScopeID)
		}
		rewriteScopedValueIDs(fact.CallReceiverValues, idMap, options.ScopeID)
		rewriteScopedValueIDs(fact.CallReceiverContentValues, idMap, options.ScopeID)
		if id, ok := idMap[fact.CallerCallable]; ok {
			fact.CallerCallable = id
		} else if fact.CallerCallable != "" {
			fact.CallerCallable = basetypes.RescopeToNodeID(fact.CallerCallable, options.ScopeID)
		}
		if id, ok := idMap[fact.MemoryLocation]; ok {
			fact.MemoryLocation = id
		}
		if id, ok := idMap[fact.SourceKey]; ok {
			fact.SourceKey = id
			fact.UnresolvedSource = nil
		} else if fact.SourceKey != "" && !dataflowFactIsExternal(fact) {
			fact.RescopeSource(options.ScopeID)
		}
		if id, ok := idMap[fact.TargetID]; ok {
			fact.TargetID = id
			fact.UnresolvedTarget = nil
		} else if fact.TargetID != "" && !dataflowFactIsExternal(fact) {
			edge := basetypes.Edge{To: fact.TargetID, UnresolvedTarget: fact.UnresolvedTarget}
			edge.RescopeTarget(options.ScopeID)
			fact.TargetID, fact.UnresolvedTarget = edge.To, edge.UnresolvedTarget
		}
	}
	rewriteScopedConstValues(result.ConstValues, idMap)
	return repairs, issues, nil
}

// validateSyntheticTargets checks prepared declarations before any node IDs change.
func validateSyntheticTargets(result *basetypes.ExtractionResult) error {
	for _, edge := range result.Edges {
		if edge == nil || edge.SyntheticTarget == nil {
			continue
		}
		if err := edge.ValidateSyntheticTarget(); err != nil {
			return err
		}
		if node := result.NodeByID(edge.To); node != nil && node.ID == edge.To &&
			!edge.SyntheticTarget.SameNodeIdentity(node.IdentityTarget()) {
			return fmt.Errorf("%w: %q denotes different node and synthetic target facts", basetypes.ErrNodeIdentityCollision, edge.To)
		}
	}
	return nil
}
func dataflowFactIsExternal(fact *basetypes.DataflowFact) bool {
	return fact != nil && (basetypes.IsExternalModuleClass(fact.TargetModuleClass) || fact.ResolutionState == basetypes.ResolutionExternal || fact.CallBoundaryKind != basetypes.CallBoundaryCode)
}
func countScopeRepairs(result *basetypes.ExtractionResult, repoPrefix, workspaceID, projectID, scopeID string) RepairStats {
	var stats RepairStats
	for _, node := range result.Nodes {
		if node == nil {
			continue
		}
		if node.RepoPrefix != repoPrefix || node.WorkspaceID != workspaceID || node.ProjectID != projectID || node.ScopeID != scopeID {
			stats.Nodes++
		}
		if node.FilePath != ScopedFilePath(node.FilePath) {
			stats.Paths++
		}
	}
	for _, edge := range result.Edges {
		if edge == nil {
			continue
		}
		if scopeMetaNeedsRepair(edge.Meta, repoPrefix, workspaceID, projectID, scopeID) || edge.SourceFile != ScopedFilePath(edge.SourceFile) {
			stats.Edges++
			if edge.SourceFile != ScopedFilePath(edge.SourceFile) {
				stats.Paths++
			}
		}
		if !basetypes.IsExternalEdge(edge) {
			if toNode, unresolved := edge.UnresolvedTargetInfo(); unresolved && toNode.ScopeID != scopeID {
				stats.Targets++
			}
		}
	}
	for _, value := range result.ConstValues {
		if value != nil && value.FilePath != ScopedFilePath(value.FilePath) {
			stats.Paths++
		}
	}
	return stats
}
func scopeMetaNeedsRepair(meta map[string]any, repoPrefix, workspaceID, projectID, scopeID string) bool {
	return graphboundary.MetaString(meta, basetypes.MetaRepoPrefix) != repoPrefix ||
		graphboundary.MetaString(meta, basetypes.MetaWorkspaceID) != workspaceID ||
		graphboundary.MetaString(meta, basetypes.MetaScopeID) != scopeID ||
		graphboundary.MetaString(meta, basetypes.MetaProjectID) != projectID
}

// RewriteScopedNodes applies identity to nodes and returns their old-to-new ID map.
func RewriteScopedNodes(ctx context.Context, nodes []*basetypes.Node, options ApplyOptions) (map[string]string, []buildidentity.Resolution, error) {
	identity := IndexContext{WorkspaceID: options.WorkspaceID, RepoPrefix: options.RepoPrefix, ProjectID: options.ProjectID, ScopeID: options.ScopeID, RepositoryRoot: options.RepositoryRoot, ProjectRoot: options.ProjectRoot, BuildIdentityProvider: options.BuildIdentityProvider}
	if err := identity.Validate(); err != nil {
		return nil, nil, err
	}
	prepared := make([]*basetypes.Node, len(nodes))
	idMap := make(map[string]string, len(nodes))
	var nativeNodes map[string]*basetypes.Node
	issues := make([]buildidentity.Resolution, 0, 1)
	for index, node := range nodes {
		if node == nil {
			continue
		}
		oldID := node.ID
		candidate := graph_store.CloneNode(node)
		candidate.FilePath = ScopedFilePath(candidate.FilePath)
		resolution, err := applyNodeScope(ctx, candidate, identity, options.FriendProjects)
		if err != nil {
			return nil, nil, err
		}
		if resolution.Status != "" && resolution.Status != buildidentity.ResolutionResolved {
			issues = appendResolutionIssue(issues, resolution)
		}
		for _, issue := range resolution.Issues {
			issues = appendResolutionIssue(issues, buildidentity.Resolution{Status: issue.Status, Message: issue.Message})
		}
		native := node.HasNativeIdentity()
		if native {
			basetypes.NormalizeNodeLocation(candidate)
			candidate.ID = candidate.IdentityTarget().NativeNodeID()
			if previous, ok := idMap[oldID]; ok && previous != candidate.ID {
				return nil, nil, fmt.Errorf("%w: %q", graph_store.ErrNativeNodeCollision, oldID)
			}
			if err := graph_store.CheckNativeNodeReplacement(nativeNodes[candidate.ID], candidate); err != nil {
				return nil, nil, err
			}
			if nativeNodes == nil {
				nativeNodes = make(map[string]*basetypes.Node)
			}
			nativeNodes[candidate.ID] = candidate
		} else {
			candidate.InitNodeID()
		}
		if candidate.Meta != nil {
			if _, ok := candidate.Meta[basetypes.MetaContractNodeID].(string); ok {
				candidate.Meta[basetypes.MetaContractNodeID] = candidate.ID
			}
		}
		prepared[index] = candidate
		if oldID != "" {
			idMap[oldID] = candidate.ID
		}
		if !native {
			for _, alias := range callableIdentityAliases(node) {
				idMap[alias] = candidate.ID
			}
		}
	}
	for index, candidate := range prepared {
		if candidate != nil {
			*nodes[index] = *candidate
		}
	}
	return idMap, issues, nil
}

func callableIdentityAliases(node *basetypes.Node) []string {
	if node == nil {
		return nil
	}
	aliases := make([]string, 0, 3)
	for _, strip := range []struct{ qualName, argCount bool }{{qualName: true}, {argCount: true}, {qualName: true, argCount: true}} {
		alias := graph_store.CloneNode(node)
		if strip.qualName {
			alias.QualName = ""
		}
		if strip.argCount {
			alias.ArgCount = nil
		}
		alias.InitNodeID()
		if alias.ID != "" {
			aliases = append(aliases, alias.ID)
		}
	}
	return aliases
}

func appendResolutionIssue(issues []buildidentity.Resolution, incoming buildidentity.Resolution) []buildidentity.Resolution {
	for _, issue := range issues {
		if issue.Status == incoming.Status && issue.Message == incoming.Message {
			return issues
		}
	}
	return append(issues, incoming)
}

func applyNodeScope(ctx context.Context, node *basetypes.Node, identity IndexContext, friends map[string][]string) (buildidentity.Resolution, error) {
	resolution, err := identity.ApplyNodeResolution(ctx, node)
	if err != nil {
		return buildidentity.Resolution{}, err
	}
	applyFriendProjectAccess(node, friends)
	graphboundary.RemoveNodeScopeMeta(&node.Meta)
	if node.TypeName == "" && node.Meta != nil {
		if receiver, ok := node.Meta[basetypes.MetaReceiver].(string); ok {
			node.TypeName = receiver
		}
	}
	return resolution, nil
}

// applyFriendProjectAccess stamps canonical project identities from index configuration.
func applyFriendProjectAccess(node *basetypes.Node, friends map[string][]string) {
	if node == nil || len(friends) == 0 {
		return
	}
	projectFriends := friends[node.ProjectID]
	if len(projectFriends) == 0 {
		return
	}
	canonical := make([]string, 0, len(friends))
	seen := make(map[string]struct{}, len(friends))
	for _, projectID := range projectFriends {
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
	boundaries := callable.AccessScopes(node)
	for index := range boundaries {
		if supportsAccessGrants(boundaries[index]) {
			for _, identity := range canonical {
				boundaries[index].Grants = appendUniqueGrant(boundaries[index].Grants, basetypes.AccessGrant{Identity: identity, Origin: basetypes.AccessGrantOriginConfiguration})
			}
		}
	}
	callable.SetAccessScopes(node, boundaries)
	if err := callable.NormalizeAccessScopes(node); err != nil {
		node.AccessScopeState = basetypes.AccessScopeStateIncomplete
	}
}

// ApplyFriendProjectAccess applies configured project grants to a node.
func ApplyFriendProjectAccess(node *basetypes.Node, friends map[string][]string) {
	applyFriendProjectAccess(node, friends)
}

func appendUniqueGrant(current []basetypes.AccessGrant, incoming basetypes.AccessGrant) []basetypes.AccessGrant {
	for _, grant := range current {
		if grant.Identity == incoming.Identity && grant.Origin == incoming.Origin {
			return current
		}
	}
	return append(current, incoming)
}

func supportsAccessGrants(boundary basetypes.AccessScopeFact) bool {
	return boundary.Origin == basetypes.AccessScopeOriginDeclaration && boundary.Scope == basetypes.AccessScopeProject
}
func rewriteScopedEdges(edges []*basetypes.Edge, idMap map[string]string, repoPrefix, workspaceID, projectID, scopeID string) {
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		edge.SourceFile = ScopedFilePath(edge.SourceFile)
		if id, ok := idMap[edge.From]; ok {
			edge.SetSourceID(id)
		} else if edge.UnresolvedSource != nil && !basetypes.IsExternalEdge(edge) {
			edge.RescopeVirtualSource(scopeID)
		}
		rewriteScopedMetadataIDs(edge.Meta, idMap)
		graphboundary.RewriteCandidateMetadataIDs(edge, idMap)
		graphboundary.ApplyScopeMeta(&edge.Meta, repoPrefix, workspaceID, projectID, scopeID)
		rewriteScopedEdgeTarget(edge, idMap, scopeID)
	}
}

// rewriteScopedMetadataIDs keeps node and edge binding references in the same identity domain.
func rewriteScopedMetadataIDs(meta map[string]any, idMap map[string]string) {
	basetypes.RewriteValueBindingReferences(meta, func(value string) string {
		if id, exists := idMap[value]; exists {
			return id
		}
		return value
	})
	for _, key := range []string{
		basetypes.MetaContractNodeID, basetypes.MetaFrameworkRuntimeEntryID,
		basetypes.MetaFrameworkSourceContractID, basetypes.MetaFrameworkTargetCallableID,
		basetypes.MetaFrameworkTargetValueID,
	} {
		value, _ := meta[key].(string)
		if id, exists := idMap[value]; exists {
			meta[key] = id
		}
	}
}
func rewriteScopedEdgeTarget(edge *basetypes.Edge, idMap map[string]string, scopeID string) {
	if id, ok := idMap[edge.To]; ok {
		edge.SetTargetID(id)
		return
	}
	if edge.To == "" || basetypes.IsExternalEdge(edge) && (edge.SyntheticTarget == nil || edge.SyntheticTarget.ScopeID != "") {
		return
	}
	edge.RescopeTarget(scopeID)
}
func rewriteScopedConstValues(values []*basetypes.ConstValue, idMap map[string]string) {
	for _, value := range values {
		if value == nil {
			continue
		}
		value.FilePath = ScopedFilePath(value.FilePath)
		if id, ok := idMap[value.NodeID]; ok {
			value.NodeID = id
		}
	}
}

// rewriteScopedValueIDs applies the same identity mapping to object and content reference lists.
func rewriteScopedValueIDs(values []string, idMap map[string]string, scopeID string) {
	for index, value := range values {
		if id, ok := idMap[value]; ok {
			values[index] = id
		} else {
			values[index] = basetypes.RescopeToNodeID(value, scopeID)
		}
	}
}

// ScopedFilePath returns a normalized repository-relative path for comparisons.
func ScopedFilePath(filePath string) string {
	if normalized, err := scope.NormalizeRepositoryPath(filePath); err == nil {
		return normalized
	}
	return strings.TrimPrefix(filepath.ToSlash(filePath), "./")
}
