package query

import (
	"sort"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// SearchSymbols 根据名称、路径或模糊词检索符号节点。
//
// 入参：
//   - req：查询文本、限制数量、仓库前缀、语言和节点类型过滤条件。
//
// 返回值：
//   - []SymbolSearchHit：排序后的符号命中及关联边证据。
//   - error：查询为空时返回 ErrEmptyQuery。
func (s *Service) SearchSymbols(req SearchSymbolsRequest) ([]SymbolSearchHit, error) {
	if req.Query == "" {
		return nil, ErrEmptyQuery
	}
	limit := clampLimit(req.Limit)
	kindFilter := nodeKindSet(req.Kinds)
	if bundles, ok := s.searchSymbolBundles(req.Query, limit*2); ok {
		return s.decorateResolution(filterBundleHits(bundles, req.RepoPrefix, req.Language, kindFilter, limit), req, kindFilter), nil
	}
	if hits, ok := s.searchSymbolFTS(req.Query, limit*2); ok {
		return s.decorateResolution(s.filterFTSHits(hits, req.RepoPrefix, req.Language, kindFilter, limit), req, kindFilter), nil
	}
	return s.decorateResolution(s.searchSymbolsFallback(req, limit, kindFilter), req, kindFilter), nil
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

func (s *Service) searchSymbolBundles(query string, limit int) ([]graph_store.SymbolBundle, bool) {
	searcher, ok := s.store.(graph_store.SymbolBundleSearcher)
	if !ok {
		return nil, false
	}
	bundles, err := searcher.SearchSymbolBundles(query, limit)
	if err != nil {
		return nil, false
	}
	return bundles, true
}

func (s *Service) searchSymbolFTS(query string, limit int) ([]graph_store.SymbolHit, bool) {
	searcher, ok := s.store.(graph_store.SymbolSearcher)
	if !ok {
		return nil, false
	}
	hits, err := searcher.SearchSymbols(query, limit)
	if err != nil {
		return nil, false
	}
	return hits, true
}

func filterBundleHits(
	bundles []graph_store.SymbolBundle,
	repoPrefix string,
	language string,
	kindFilter map[basetypes.NodeKind]bool,
	limit int,
) []SymbolSearchHit {
	out := make([]SymbolSearchHit, 0, min(len(bundles), limit))
	for _, b := range bundles {
		if !nodeAllowed(b.Node, repoPrefix, language, kindFilter) {
			continue
		}
		out = append(out, SymbolSearchHit{
			Node:     nodeInfo(b.Node),
			Score:    b.Score,
			InEdges:  edgeInfos(b.InEdges, defaultMaxEdges, nil),
			OutEdges: edgeInfos(b.OutEdges, defaultMaxEdges, nil),
		})
		if len(out) >= limit {
			break
		}
	}
	return out
}

func (s *Service) filterFTSHits(
	hits []graph_store.SymbolHit,
	repoPrefix string,
	language string,
	kindFilter map[basetypes.NodeKind]bool,
	limit int,
) []SymbolSearchHit {
	out := make([]SymbolSearchHit, 0, min(len(hits), limit))
	for _, h := range hits {
		n := readNode(s.store, h.NodeID)
		if !nodeAllowed(n, repoPrefix, language, kindFilter) {
			continue
		}
		out = append(out, s.symbolHit(n, h.Score))
		if len(out) >= limit {
			break
		}
	}
	return out
}

func (s *Service) searchSymbolsFallback(
	req SearchSymbolsRequest,
	limit int,
	kindFilter map[basetypes.NodeKind]bool,
) []SymbolSearchHit {
	candidates := append([]*basetypes.Node{}, readNodesByName(s.store, req.Query)...)
	if len(candidates) < limit {
		candidates = append(candidates, readNodesContaining(s.store, req.Query, limit*2)...)
	}
	sortNodes(candidates)
	out := make([]SymbolSearchHit, 0, limit)
	seen := make(map[string]bool, len(candidates))
	for _, n := range candidates {
		if !nodeAllowed(n, req.RepoPrefix, req.Language, kindFilter) || seen[n.ID] {
			continue
		}
		seen[n.ID] = true
		out = append(out, s.symbolHit(n, fallbackScore(n, req.Query)))
		if len(out) >= limit {
			break
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].Node.ID < out[j].Node.ID
	})
	return out
}

func (s *Service) symbolHit(n *basetypes.Node, score float64) SymbolSearchHit {
	if n == nil {
		return SymbolSearchHit{}
	}
	return SymbolSearchHit{
		Node:     nodeInfo(n),
		Score:    score,
		InEdges:  edgeInfos(readInEdges(s.store, n.ID), defaultMaxEdges, nil),
		OutEdges: edgeInfos(readOutEdges(s.store, n.ID), defaultMaxEdges, nil),
	}
}

// nodeAllowed checks whether a node passes repo prefix, language, and kind filters.
func nodeAllowed(
	n *basetypes.Node,
	repoPrefix string,
	language string,
	kindFilter map[basetypes.NodeKind]bool,
) bool {
	if n == nil {
		return false
	}
	if repoPrefix != "" && n.RepoPrefix != repoPrefix {
		return false
	}
	if language != "" && n.Language != language {
		return false
	}
	return len(kindFilter) == 0 || kindFilter[n.Kind]
}

func fallbackScore(n *basetypes.Node, query string) float64 {
	if n == nil {
		return 0
	}
	if n.Name == query || n.QualName == query || n.ID == query {
		return 1
	}
	return 0.5
}
