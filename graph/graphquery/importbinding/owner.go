package importbinding

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// OwnerState describes whether a canonical graph owner was selected.
type OwnerState string

const (
	OwnerMissing   OwnerState = "missing"
	OwnerResolved  OwnerState = "resolved"
	OwnerAmbiguous OwnerState = "ambiguous"
)

// OwnerSelection contains one stable owner lookup result.
type OwnerSelection struct {
	Key        string
	State      OwnerState
	Owner      *basetypes.Node
	Candidates []*basetypes.Node
}

// FindSourceOwners resolves canonical file owners for paths inside one complete scope.
func FindSourceOwners(ctx context.Context, reader graph_store.ContextNodeQueryReader, codeScope scope.CodeScope, filePaths []string) ([]OwnerSelection, error) {
	if err := scope.ValidateCodeScope(codeScope); err != nil {
		return nil, fmt.Errorf("find source owners: %w", err)
	}
	keys := canonicalKeys(filePaths, canonicalPath)
	if len(keys) == 0 {
		return nil, nil
	}
	nodes, err := reader.QueryNodesContext(ctx, scopedNodeQuery(codeScope, []string{string(basetypes.KindFile)}, nil, keys))
	if err != nil {
		return nil, err
	}
	byPath := make(map[string][]*basetypes.Node)
	for _, node := range nodes {
		if node != nil && node.Kind == basetypes.KindFile {
			path := canonicalPath(node.FilePath)
			byPath[path] = append(byPath[path], node)
		}
	}
	return selectOwners(keys, byPath, false), nil
}

// FindCanonicalOwners resolves File, Package, or Module owners for unit IDs in priority order.
func FindCanonicalOwners(ctx context.Context, reader graph_store.ContextNodeQueryReader, codeScope scope.CodeScope, unitIDs []string) ([]OwnerSelection, error) {
	if err := scope.ValidateCodeScope(codeScope); err != nil {
		return nil, fmt.Errorf("find canonical owners: %w", err)
	}
	keys := canonicalKeys(unitIDs, strings.TrimSpace)
	if len(keys) == 0 {
		return nil, nil
	}
	nodes, err := reader.QueryNodesContext(ctx, scopedNodeQuery(codeScope, []string{
		string(basetypes.KindFile), string(basetypes.KindPackage), string(basetypes.KindModule),
	}, keys, nil))
	if err != nil {
		return nil, err
	}
	byUnit := make(map[string][]*basetypes.Node)
	for _, node := range nodes {
		if node != nil && ownerPriority(node.Kind) >= 0 {
			byUnit[node.UnitID] = append(byUnit[node.UnitID], node)
		}
	}
	return selectOwners(keys, byUnit, true), nil
}

// FindCanonicalOwnersInWorkspace resolves canonical owners for globally unique unit IDs within one workspace.
func FindCanonicalOwnersInWorkspace(ctx context.Context, reader graph_store.ContextNodeQueryReader, workspaceID string, unitIDs []string) ([]OwnerSelection, error) {
	if strings.TrimSpace(workspaceID) == "" {
		return nil, fmt.Errorf("find workspace canonical owners: workspace id is required")
	}
	keys := canonicalKeys(unitIDs, strings.TrimSpace)
	if len(keys) == 0 {
		return nil, nil
	}
	nodes, err := reader.QueryNodesContext(ctx, graph_store.NodeQuery{
		Kinds:        []string{string(basetypes.KindFile), string(basetypes.KindPackage), string(basetypes.KindModule)},
		WorkspaceIDs: []string{workspaceID}, UnitIDs: keys,
	})
	if err != nil {
		return nil, err
	}
	byUnit := make(map[string][]*basetypes.Node)
	for _, node := range nodes {
		if node != nil && ownerPriority(node.Kind) >= 0 {
			byUnit[node.UnitID] = append(byUnit[node.UnitID], node)
		}
	}
	return selectOwners(keys, byUnit, true), nil
}

func scopedNodeQuery(codeScope scope.CodeScope, kinds, unitIDs, filePaths []string) graph_store.NodeQuery {
	return graph_store.NodeQuery{
		Kinds: kinds, WorkspaceIDs: []string{codeScope.WorkspaceID}, RepoPrefixes: []string{codeScope.RepoPrefix},
		ProjectIDs: []string{codeScope.ProjectID}, ScopeIDs: []string{codeScope.ScopeID}, UnitIDs: unitIDs, FilePaths: filePaths,
	}
}

func selectOwners(keys []string, indexed map[string][]*basetypes.Node, prioritize bool) []OwnerSelection {
	result := make([]OwnerSelection, 0, len(keys))
	for _, key := range keys {
		candidates := append([]*basetypes.Node(nil), indexed[key]...)
		sortOwnerCandidates(candidates)
		if prioritize && len(candidates) > 0 {
			best := ownerPriority(candidates[0].Kind)
			candidates = candidates[:countPriority(candidates, best)]
		}
		selection := OwnerSelection{Key: key, State: OwnerMissing, Candidates: candidates}
		if len(candidates) == 1 {
			selection.State = OwnerResolved
			selection.Owner = candidates[0]
		} else if len(candidates) > 1 {
			selection.State = OwnerAmbiguous
		}
		result = append(result, selection)
	}
	return result
}

func sortOwnerCandidates(nodes []*basetypes.Node) {
	sort.Slice(nodes, func(i, j int) bool {
		if ownerPriority(nodes[i].Kind) != ownerPriority(nodes[j].Kind) {
			return ownerPriority(nodes[i].Kind) < ownerPriority(nodes[j].Kind)
		}
		return nodes[i].ID < nodes[j].ID
	})
}

func countPriority(nodes []*basetypes.Node, priority int) int {
	for index, node := range nodes {
		if ownerPriority(node.Kind) != priority {
			return index
		}
	}
	return len(nodes)
}

func ownerPriority(kind basetypes.NodeKind) int {
	switch kind {
	case basetypes.KindFile:
		return 0
	case basetypes.KindPackage:
		return 1
	case basetypes.KindModule:
		return 2
	default:
		return -1
	}
}

func canonicalKeys(values []string, normalize func(string) string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = normalize(value)
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}
