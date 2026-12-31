package flowquery

import (
	"context"
	"fmt"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

func newScopeFilter(req toolscontract.FlowPathRequest) toolscontract.ScopeFilter {
	return toolscontract.ScopeFilter{
		WorkspaceID: req.WorkspaceID, RepoPrefix: req.RepoPrefix, ProjectID: req.ProjectID,
		ScopeID: req.ScopeID,
	}
}

func (s *Service) existingNodeIDs(ctx context.Context, ids []string, filter toolscontract.ScopeFilter, req toolscontract.FlowPathRequest) (map[string]bool, error) {
	nodes, err := s.store.GetNodesByIDsContext(ctx, ids)
	if err != nil {
		return nil, err
	}
	existing := make(map[string]bool, len(ids))
	for _, id := range ids {
		if nodes[id] != nil {
			existing[id] = matchesScope(nodes[id], filter) && matchesEndpoint(nodes[id], req)
			continue
		}
		existing[id], err = s.edgeEndpointExists(ctx, id, filter, req)
		if err != nil {
			return nil, err
		}
	}
	return existing, nil
}

// ExistingEndpoints applies graph identity and endpoint filters before
// traversal so rejected roots never consume traversal budget.
func (s *Service) ExistingEndpoints(ctx context.Context, ids []string, req toolscontract.FlowPathRequest) (map[string]bool, error) {
	return s.existingNodeIDs(ctx, ids, newScopeFilter(req), req)
}

func (s *Service) edgeEndpointExists(ctx context.Context, id string, filter toolscontract.ScopeFilter, req toolscontract.FlowPathRequest) (bool, error) {
	in, err := graph_store.ReadInEdgesStrict(ctx, s.store, id)
	if err != nil {
		return false, err
	}
	if _, err := basetypes.ParseNativeID(id); err == nil {
		target, err := nativeVirtualTarget(id, in)
		if err != nil || target.ID == "" {
			return false, err
		}
		return matchesVirtualTarget(target, filter, req), nil
	}
	out, err := graph_store.ReadOutEdgesStrict(ctx, s.store, id)
	if err != nil {
		return false, err
	}
	if len(out) == 0 && len(in) == 0 {
		return false, nil
	}
	target := basetypes.ToNodeFromID(id)
	return matchesVirtualTarget(target, filter, req), nil
}

// nativeVirtualTarget reads and verifies the attached facts of a target without a node row.
func nativeVirtualTarget(id string, incoming []*basetypes.Edge) (basetypes.ToNode, error) {
	var target basetypes.ToNode
	for _, edge := range incoming {
		if edge.To != id || edge.UnresolvedTarget == nil {
			continue
		}
		if err := edge.ValidateUnresolvedTarget(); err != nil {
			return basetypes.ToNode{}, err
		}
		candidate := *edge.UnresolvedTarget
		if target.ID != "" && (!target.SameNodeIdentity(candidate) || target.WorkspaceID != candidate.WorkspaceID ||
			target.RepoPrefix != candidate.RepoPrefix || target.ProjectID != candidate.ProjectID) {
			return basetypes.ToNode{}, fmt.Errorf("%w: conflicting virtual target %q", graph_store.ErrNativeNodeCollision, id)
		}
		target = candidate
	}
	return target, nil
}

// matchesVirtualTarget applies the public endpoint filters to a virtual graph target.
func matchesVirtualTarget(target basetypes.ToNode, filter toolscontract.ScopeFilter, req toolscontract.FlowPathRequest) bool {
	pseudo := &basetypes.Node{Kind: target.NodeKind, Language: target.Language, PkgName: target.PkgName,
		RepoPrefix: target.RepoPrefix, WorkspaceID: target.WorkspaceID, ProjectID: target.ProjectID, ScopeID: target.ScopeID}
	return matchesScope(pseudo, filter) && matchesEndpoint(pseudo, req)
}

func (s *Service) pathMatchesScope(ctx context.Context, ids []string, filter toolscontract.ScopeFilter) (bool, error) {
	if filter == (toolscontract.ScopeFilter{}) {
		return true, nil
	}
	for _, id := range ids {
		node, err := s.store.GetNodeContext(ctx, id)
		if err != nil {
			return false, err
		}
		if node != nil {
			if !matchesScope(node, filter) {
				return false, nil
			}
			continue
		}
		matched, endpointErr := s.edgeEndpointExists(ctx, id, filter, toolscontract.FlowPathRequest{})
		if endpointErr != nil {
			return false, endpointErr
		}
		if !matched {
			return false, nil
		}
	}
	return true, nil
}

func matchesEndpoint(node *basetypes.Node, req toolscontract.FlowPathRequest) bool {
	if node == nil {
		return false
	}
	packages := append([]string(nil), req.Packages...)
	if value := strings.TrimSpace(req.Package); value != "" {
		packages = append(packages, value)
	}
	languages := append([]string(nil), req.Languages...)
	if value := strings.TrimSpace(req.Language); value != "" {
		languages = append(languages, value)
	}
	return matchesString(packages, node.PkgName, false) &&
		matchesString(languages, node.Language, true) && matchesNodeKind(req.NodeKinds, node.Kind)
}

func matchesString(values []string, actual string, fold bool) bool {
	if len(values) == 0 {
		return true
	}
	for _, value := range values {
		if (fold && strings.EqualFold(strings.TrimSpace(value), actual)) || (!fold && strings.TrimSpace(value) == actual) {
			return true
		}
	}
	return false
}

func matchesNodeKind(values []basetypes.NodeKind, actual basetypes.NodeKind) bool {
	if len(values) == 0 {
		return true
	}
	for _, value := range values {
		if value == actual {
			return true
		}
	}
	return false
}

func matchesScope(node *basetypes.Node, filter toolscontract.ScopeFilter) bool {
	if node == nil {
		return false
	}
	return (filter.WorkspaceID == "" || node.WorkspaceID == filter.WorkspaceID) &&
		(filter.RepoPrefix == "" || node.RepoPrefix == filter.RepoPrefix) &&
		(filter.ProjectID == "" || node.ProjectID == filter.ProjectID) &&
		(filter.ScopeID == "" || node.ScopeID == filter.ScopeID) &&
		(filter.Package == "" || node.PkgName == filter.Package) &&
		(filter.Language == "" || strings.EqualFold(node.Language, filter.Language))
}
