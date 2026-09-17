package flowquery

import (
	"context"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

func newScopeFilter(req toolscontract.FlowPathRequest) toolscontract.ScopeFilter {
	return toolscontract.ScopeFilter{
		WorkspaceID: req.WorkspaceID, RepoPrefix: req.RepoPrefix, ProjectID: req.ProjectID,
		ScopeID: req.ScopeID, Package: strings.TrimSpace(req.Package),
		Language: strings.ToLower(strings.TrimSpace(req.Language)),
	}
}

func (s *Service) existingNodeIDs(ctx context.Context, ids []string, filter toolscontract.ScopeFilter) (map[string]bool, error) {
	nodes, err := s.store.GetNodesByIDsContext(ctx, ids)
	if err != nil {
		return nil, err
	}
	existing := make(map[string]bool, len(ids))
	for _, id := range ids {
		if nodes[id] != nil {
			existing[id] = matchesScope(nodes[id], filter)
			continue
		}
		existing[id], err = s.edgeEndpointExists(ctx, id, filter)
		if err != nil {
			return nil, err
		}
	}
	return existing, nil
}

func (s *Service) edgeEndpointExists(ctx context.Context, id string, filter toolscontract.ScopeFilter) (bool, error) {
	out, err := graph_store.ReadOutEdgesStrict(ctx, s.store, id)
	if err != nil {
		return false, err
	}
	in, err := graph_store.ReadInEdgesStrict(ctx, s.store, id)
	if err != nil {
		return false, err
	}
	if len(out) == 0 && len(in) == 0 {
		return false, nil
	}
	if filter == (toolscontract.ScopeFilter{}) {
		return true, nil
	}
	target := basetypes.ToNodeFromID(id)
	pseudo := &basetypes.Node{ID: id, Kind: target.NodeKind, Name: target.SymbolName(), QualName: target.QualName, FilePath: target.FilePath, StartLine: target.StartLine, Language: target.Language, RepoPrefix: target.RepoPrefix, WorkspaceID: target.WorkspaceID, ProjectID: target.ProjectID, ScopeID: target.ScopeID}
	return matchesScope(pseudo, filter), nil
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
		if node != nil && matchesScope(node, filter) {
			continue
		}
		matched, endpointErr := s.edgeEndpointExists(ctx, id, filter)
		if endpointErr != nil {
			return false, endpointErr
		}
		if !matched {
			return false, nil
		}
	}
	return true, nil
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
