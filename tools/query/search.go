package query

import (
	"context"

	"github.com/winezer0/parser/basetypes"
)

// SearchSymbols preserves the narrow symbol-search contract over the hybrid engine.
func (s *Service) SearchSymbols(req SearchSymbolsRequest) ([]SymbolSearchHit, error) {
	hits, err := s.searchCode(context.Background(), SearchCodeRequest{
		Query: req.Query, Limit: req.Limit, RepoPrefix: req.RepoPrefix,
		Language: req.Language, Kinds: req.Kinds,
	}, true)
	if err != nil {
		return nil, err
	}
	result := make([]SymbolSearchHit, 0, len(hits))
	for _, hit := range hits {
		result = append(result, SymbolSearchHit{
			Node: hit.Node, Score: hit.Score, InEdges: hit.InEdges, OutEdges: hit.OutEdges,
		})
	}
	kinds := nodeKindSet(req.Kinds)
	return s.decorateResolution(result, req, kinds), nil
}

func (s *Service) decorateResolution(hits []SymbolSearchHit, req SearchSymbolsRequest, kinds map[basetypes.NodeKind]bool) []SymbolSearchHit {
	if len(hits) == 0 {
		return hits
	}
	exactCount := s.exactCandidateCount(req, kinds)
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
	return hits
}

func (s *Service) exactCandidateCount(req SearchSymbolsRequest, kinds map[basetypes.NodeKind]bool) int {
	if node := readNode(s.store, req.Query); nodeAllowed(node, req.RepoPrefix, req.Language, kinds) {
		return 1
	}
	if node := readNodeByQualName(s.store, req.Query); nodeAllowed(node, req.RepoPrefix, req.Language, kinds) {
		return 1
	}
	count := 0
	for _, node := range readNodesByName(s.store, req.Query) {
		if nodeAllowed(node, req.RepoPrefix, req.Language, kinds) {
			count++
		}
	}
	return count
}

func nodeAllowed(n *basetypes.Node, repoPrefix, language string, kinds map[basetypes.NodeKind]bool) bool {
	if n == nil || (repoPrefix != "" && n.RepoPrefix != repoPrefix) || (language != "" && n.Language != language) {
		return false
	}
	return len(kinds) == 0 || kinds[n.Kind]
}
