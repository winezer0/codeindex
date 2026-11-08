package queryserv

import (
	"context"

	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// SearchSymbols preserves the narrow symbol-search contract over the hybrid engine.
func (s *Service) SearchSymbols(ctx context.Context, req toolscontract.SearchSymbolsRequest) ([]toolscontract.SymbolSearchHit, error) {
	hits, err := s.searchCode(ctx, toolscontract.SearchCodeRequest{
		Query: req.Query, Limit: req.Limit, WorkspaceID: req.WorkspaceID, RepoPrefix: req.RepoPrefix, ProjectID: req.ProjectID, ScopeID: req.ScopeID,
		Package: req.Package, Language: req.Language, Kinds: req.Kinds,
	}, true)
	if err != nil {
		return nil, err
	}
	result := make([]toolscontract.SymbolSearchHit, 0, len(hits))
	for _, hit := range hits {
		result = append(result, toolscontract.SymbolSearchHit{
			Node: hit.Node, Score: hit.Score, InEdges: hit.InEdges, OutEdges: hit.OutEdges,
		})
	}
	kinds := nodeKindSet(req.Kinds)
	return s.decorateResolution(ctx, result, req, kinds)
}
func (s *Service) decorateResolution(ctx context.Context, hits []toolscontract.SymbolSearchHit, req toolscontract.SearchSymbolsRequest, kinds map[basetypes.NodeKind]bool) ([]toolscontract.SymbolSearchHit, error) {
	if len(hits) == 0 {
		return hits, nil
	}
	exactCount, err := s.exactCandidateCount(ctx, req, kinds)
	if err != nil {
		return nil, err
	}
	state := toolscontract.SymbolResolutionStateFuzzy
	if exactCount == 1 {
		state = toolscontract.SymbolResolutionStateExact
	} else if exactCount > 1 {
		state = toolscontract.SymbolResolutionStateAmbiguous
	}
	recommended := -1
	for index, hit := range hits {
		if state == toolscontract.SymbolResolutionStateExact && (hit.Node.ID == req.Query || hit.Node.QualName == req.Query || hit.Node.Name == req.Query) {
			recommended = index
			break
		}
	}
	for index := range hits {
		hits[index].ResolutionState = state
		hits[index].CandidateCount = exactCount
		hits[index].Recommended = index == recommended
	}
	return hits, nil
}
func (s *Service) exactCandidateCount(ctx context.Context, req toolscontract.SearchSymbolsRequest, kinds map[basetypes.NodeKind]bool) (int, error) {
	if node, err := readNode(ctx, s.store, req.Query); err != nil {
		return 0, err
	} else if searchNodeAllowed(node, req, kinds) {
		return 1, nil
	}
	if node, err := readNodeByQualName(ctx, s.store, req.Query); err != nil {
		return 0, err
	} else if searchNodeAllowed(node, req, kinds) {
		return 1, nil
	}
	count := 0
	nodes, err := readNodesByName(ctx, s.store, req.Query)
	if err != nil {
		return 0, err
	}
	for _, node := range nodes {
		if searchNodeAllowed(node, req, kinds) {
			count++
		}
	}
	return count, nil
}
func searchNodeAllowed(n *basetypes.Node, req toolscontract.SearchSymbolsRequest, kinds map[basetypes.NodeKind]bool) bool {
	if n == nil || (req.WorkspaceID != "" && n.WorkspaceID != req.WorkspaceID) || (req.RepoPrefix != "" && n.RepoPrefix != req.RepoPrefix) || (req.ProjectID != "" && n.ProjectID != req.ProjectID) || (req.ScopeID != "" && n.ScopeID != req.ScopeID) || (req.Package != "" && n.PkgName != req.Package) || (req.Language != "" && n.Language != req.Language) {
		return false
	}
	return len(kinds) == 0 || kinds[n.Kind]
}
