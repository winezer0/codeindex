package query

import (
	"context"

	toolscontract "github.com/winezer0/codeindex/tools/contract"
	"github.com/winezer0/parser/basetypes"
)

// SearchSymbols preserves the narrow symbol-search contract over the hybrid engine.
func (s *Service) SearchSymbols(ctx context.Context, req toolscontract.SearchSymbolsRequest) ([]toolscontract.SymbolSearchHit, error) {
	hits, err := s.searchCode(ctx, toolscontract.SearchCodeRequest{
		Query: req.Query, Limit: req.Limit, RepoPrefix: req.RepoPrefix,
		Language: req.Language, Kinds: req.Kinds,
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
	state := "fuzzy"
	if exactCount == 1 {
		state = "exact"
	} else if exactCount > 1 {
		state = "ambiguous"
	}
	recommended := -1
	for index, hit := range hits {
		if state == "exact" && (hit.Node.ID == req.Query || hit.Node.QualName == req.Query || hit.Node.Name == req.Query) {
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
	} else if nodeAllowed(node, req.RepoPrefix, req.Language, kinds) {
		return 1, nil
	}
	if node, err := readNodeByQualName(ctx, s.store, req.Query); err != nil {
		return 0, err
	} else if nodeAllowed(node, req.RepoPrefix, req.Language, kinds) {
		return 1, nil
	}
	count := 0
	nodes, err := readNodesByName(ctx, s.store, req.Query)
	if err != nil {
		return 0, err
	}
	for _, node := range nodes {
		if nodeAllowed(node, req.RepoPrefix, req.Language, kinds) {
			count++
		}
	}
	return count, nil
}

func nodeAllowed(n *basetypes.Node, repoPrefix, language string, kinds map[basetypes.NodeKind]bool) bool {
	if n == nil || (repoPrefix != "" && n.RepoPrefix != repoPrefix) || (language != "" && n.Language != language) {
		return false
	}
	return len(kinds) == 0 || kinds[n.Kind]
}
