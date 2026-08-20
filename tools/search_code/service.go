package searchcode

import (
	"context"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

const defaultLimit = 20

func (s *Searcher) Search(ctx context.Context, req Request) ([]Hit, error) {
	if strings.TrimSpace(req.Query) == "" {
		return nil, ErrEmptyQuery
	}
	limit := req.Limit
	if limit <= 0 {
		limit = defaultLimit
	}
	if limit > 100 {
		limit = 100
	}
	kinds := make(map[basetypes.NodeKind]bool, len(req.Kinds))
	for _, kind := range req.Kinds {
		kinds[kind] = true
	}
	terms := expandTerms(req.Query)
	candidates := make(map[string]*candidate)
	if err := s.collectExact(ctx, candidates, req, kinds); err != nil {
		return nil, err
	}
	for _, term := range terms {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := s.collectStructured(ctx, candidates, req, kinds, term, limit); err != nil {
			return nil, err
		}
		if err := s.collectBundles(ctx, candidates, req, kinds, term, limit); err != nil {
			return nil, err
		}
		if !req.DisableTextSearch {
			if err := s.collectFTS(ctx, candidates, req, kinds, term, limit); err != nil {
				return nil, err
			}
		}
	}
	ordered := sortedCandidates(candidates)
	if len(ordered) > limit {
		ordered = ordered[:limit]
	}
	result := make([]Hit, 0, len(ordered))
	for _, item := range ordered {
		if !item.contextLoaded {
			var err error
			item.inEdges, err = readInEdges(ctx, s.store, item.node.ID)
			if err != nil {
				return nil, err
			}
			item.outEdges, err = readOutEdges(ctx, s.store, item.node.ID)
			if err != nil {
				return nil, err
			}
		}
		result = append(result, Hit{
			Node: item.node, Score: item.score, MatchStages: stageList(item.stages),
			MatchedTerms: termList(item.terms), InEdges: item.inEdges, OutEdges: item.outEdges,
		})
	}
	return result, nil
}

func (s *Searcher) collectExact(ctx context.Context, candidates map[string]*candidate, req Request, kinds map[basetypes.NodeKind]bool) error {
	nodes := make([]*basetypes.Node, 0, 4)
	if node, err := s.store.GetNodeContext(ctx, req.Query); err != nil {
		return err
	} else if node != nil {
		nodes = append(nodes, node)
	}
	if node, err := s.store.GetNodeByQualNameContext(ctx, req.Query); err != nil {
		return err
	} else if node != nil {
		nodes = append(nodes, node)
	}
	if found, err := s.store.FindNodesByNameContext(ctx, req.Query); err != nil {
		return err
	} else {
		nodes = append(nodes, found...)
	}
	for index, node := range nodes {
		s.addNodeRank(candidates, node, req, kinds, "exact", req.Query, 1, index+1)
	}
	return ctx.Err()
}

func (s *Searcher) collectStructured(ctx context.Context, candidates map[string]*candidate, req Request, kinds map[basetypes.NodeKind]bool, term string, limit int) error {
	query := graph_store.NodeQuery{
		Text: term, Kinds: kindStrings(req.Kinds), Languages: languageFilter(req.Language),
		WorkspaceIDs: stringFilter(req.WorkspaceID), RepositoryIDs: stringFilter(req.RepositoryID),
		RepoPrefixes: stringFilter(req.RepoPrefix), ProjectIDs: stringFilter(req.ProjectID), ScopeIDs: stringFilter(req.ScopeID), Packages: stringFilter(req.Package), Limit: limit * 4,
	}
	if reader, ok := s.store.(graph_store.ContextNodeQueryReader); ok {
		nodes, err := reader.QueryNodesContext(ctx, query)
		if err != nil {
			return err
		}
		for index, node := range nodes {
			s.addNodeRank(candidates, node, req, kinds, "keyword", term, lexicalScore(node, req.Query, term), index+1)
		}
		return nil
	}
	nodes, err := readNames(ctx, s.store, term, limit)
	if err != nil {
		return err
	}
	for index, node := range nodes {
		s.addNodeRank(candidates, node, req, kinds, "fallback", term, lexicalScore(node, req.Query, term), index+1)
	}
	return nil
}

func (s *Searcher) collectBundles(ctx context.Context, candidates map[string]*candidate, req Request, kinds map[basetypes.NodeKind]bool, term string, limit int) error {
	searcher, ok := s.store.(graph_store.ContextSymbolBundleSearcher)
	if !ok {
		return nil
	}
	bundles, err := searcher.SearchSymbolBundlesContext(ctx, term, limit*4)
	if err != nil {
		return err
	}
	for index, bundle := range bundles {
		if !s.addNodeRank(candidates, bundle.Node, req, kinds, "graph", term, lexicalScore(bundle.Node, req.Query, term), index+1) {
			continue
		}
		item := candidates[bundle.Node.ID]
		item.inEdges, item.outEdges, item.contextLoaded = bundle.InEdges, bundle.OutEdges, true
	}
	return nil
}

func (s *Searcher) collectFTS(ctx context.Context, candidates map[string]*candidate, req Request, kinds map[basetypes.NodeKind]bool, term string, limit int) error {
	searcher, ok := s.store.(graph_store.ContextSymbolSearcher)
	if !ok {
		return nil
	}
	hits, err := searcher.SearchSymbolsContext(ctx, graph_store.SymbolQuery{
		Query: term, Limit: limit * 4, RepoPrefix: req.RepoPrefix,
		Language: req.Language, Kinds: req.Kinds,
	})
	if err != nil {
		return err
	}
	return s.addFTSHits(ctx, candidates, req, kinds, term, hits)
}

func (s *Searcher) addFTSHits(ctx context.Context, candidates map[string]*candidate, req Request, kinds map[basetypes.NodeKind]bool, term string, hits []graph_store.SymbolHit) error {
	for index, hit := range hits {
		if err := ctx.Err(); err != nil {
			return err
		}
		node, err := s.store.GetNodeContext(ctx, hit.NodeID)
		if err != nil {
			return err
		}
		score := lexicalScore(node, req.Query, term)
		if hit.Score > 0 && hit.Score <= 1 && hit.Score > score {
			score = hit.Score
		}
		s.addNodeRank(candidates, node, req, kinds, "fts", term, score, index+1)
	}
	return nil
}

func (s *Searcher) addNode(candidates map[string]*candidate, node *basetypes.Node, req Request, kinds map[basetypes.NodeKind]bool, stage, term string, score float64) bool {
	return s.addNodeRank(candidates, node, req, kinds, stage, term, score, 0)
}

func (s *Searcher) addNodeRank(candidates map[string]*candidate, node *basetypes.Node, req Request, kinds map[basetypes.NodeKind]bool, stage, term string, score float64, rank int) bool {
	if !nodeAllowed(node, req, kinds) {
		return false
	}
	item := candidates[node.ID]
	if item == nil {
		item = &candidate{node: node}
		candidates[node.ID] = item
	}
	item.addRank(stage, term, rank, score)
	return true
}

func nodeAllowed(node *basetypes.Node, req Request, kinds map[basetypes.NodeKind]bool) bool {
	if node == nil || (req.WorkspaceID != "" && node.WorkspaceID != req.WorkspaceID) || (req.RepositoryID != "" && node.RepositoryID != req.RepositoryID) || (req.RepoPrefix != "" && node.RepoPrefix != req.RepoPrefix) || (req.ProjectID != "" && node.ProjectID != req.ProjectID) || (req.ScopeID != "" && node.ScopeID != req.ScopeID) || (req.Package != "" && node.PkgName != req.Package) || (req.Language != "" && node.Language != req.Language) {
		return false
	}
	return len(kinds) == 0 || kinds[node.Kind]
}

func readNames(ctx context.Context, store graph_store.ContextReader, term string, limit int) ([]*basetypes.Node, error) {
	nodes, err := store.FindNodesByNameContext(ctx, term)
	if err != nil {
		return nil, err
	}
	if len(nodes) >= limit {
		return nodes, nil
	}
	more, err := store.FindNodesByNameContainingContext(ctx, term, limit*4)
	if err != nil {
		return nil, err
	}
	return append(nodes, more...), nil
}

func readInEdges(ctx context.Context, store graph_store.ContextReader, id string) ([]*basetypes.Edge, error) {
	return store.GetInEdgesContext(ctx, id)
}

func readOutEdges(ctx context.Context, store graph_store.ContextReader, id string) ([]*basetypes.Edge, error) {
	return store.GetOutEdgesContext(ctx, id)
}

func kindStrings(kinds []basetypes.NodeKind) []string {
	values := make([]string, len(kinds))
	for i, kind := range kinds {
		values[i] = string(kind)
	}
	return values
}

func languageFilter(language string) []string {
	if language == "" {
		return nil
	}
	return []string{language}
}

func stringFilter(value string) []string {
	if value == "" {
		return nil
	}
	return []string{value}
}
