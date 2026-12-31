package queryserv

import (
	"context"
	"errors"
	"sort"
	"sync"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	querycompose "github.com/winezer0/codeindex/graph/graphquery/compose"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/codeindex/tools/entrypoint"
	"github.com/winezer0/codeindex/tools/fileops"
	"github.com/winezer0/codeindex/tools/grepcode"
	"github.com/winezer0/codeindex/tools/queryprojection"
	"github.com/winezer0/codeindex/tools/searchcode"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

const (
	defaultLimit    = 20
	defaultMaxEdges = toolscontract.DefaultSymbolEdgeLimit
	defaultMaxDepth = 6
)

// Service queries the persistent code graph through its shared reader.
type Service struct {
	syntaxRuntime      *SourceOperationRuntime
	ownsSyntaxRuntime  bool
	store              graph_store.ContextReader
	persistedStore     graph_store.ContextReader
	pathArchive        PathArchive
	archiveOverlay     *graphquery.EnrichedFactSet
	entrypointResolver *entrypoint.Resolver
	codeSearcher       *searchcode.Searcher
	grepSearcher       *grepcode.Searcher
	fileService        *fileops.Service
	callPathMu         sync.Mutex
	queryEngine        *graphquery.QueryEngine
	queryRevision      analysiscontract.Revision
	queryReady         bool
	queries            *sessionQueries
	cacheStatsMu       sync.Mutex
	cacheStats         map[string]QueryCacheStats
}

// NewService creates the protocol-neutral query service over the supplied reader.
// It does not acquire a backend read lease; callers needing an atomic multi-query snapshot must
// provide a leased reader or execute through Session.WithService.
func NewService(store graph_store.ContextReader) (*Service, error) {
	return NewServiceWithRoot(store, "")
}

// NewServiceWithRoot creates a query service with an optional raw-search root.
func NewServiceWithRoot(store graph_store.ContextReader, root string) (*Service, error) {
	return newServiceWithRuntime(store, root, NewSourceOperationRuntime(), true)
}

// NewServiceWithSyntaxRuntime borrows Session parser resources without transferring close ownership.
func NewServiceWithSyntaxRuntime(store graph_store.ContextReader, root string, runtime *SourceOperationRuntime) (*Service, error) {
	if runtime == nil {
		return nil, errors.New(sourceOperationRuntimeRequired)
	}
	return newServiceWithRuntime(store, root, runtime, false)
}

// newServiceWithRuntime assembles graph queries with explicit parser resource ownership.
func newServiceWithRuntime(store graph_store.ContextReader, root string, runtime *SourceOperationRuntime, owned bool) (*Service, error) {
	if store == nil {
		return nil, toolscontract.ErrNilStore
	}
	codeSearcher, err := searchcode.New(store)
	if err != nil {
		return nil, err
	}
	var grepSearcher *grepcode.Searcher
	var fileService *fileops.Service
	if root != "" {
		grepSearcher, err = grepcode.New(root)
		if err != nil {
			return nil, err
		}
		fileService, err = fileops.New(fileops.Config{RepoRoot: root})
		if err != nil {
			return nil, err
		}
	}
	return &Service{
		syntaxRuntime:      runtime,
		ownsSyntaxRuntime:  owned,
		store:              store,
		persistedStore:     store,
		entrypointResolver: entrypoint.NewResolver(store),
		codeSearcher:       codeSearcher,
		grepSearcher:       grepSearcher,
		fileService:        fileService,
	}, nil
}

// graphQueryEngine returns the revision-scoped canonical graph-query engine.
func (s *Service) graphQueryEngine(ctx context.Context) (*graphquery.QueryEngine, error) {
	s.callPathMu.Lock()
	defer s.callPathMu.Unlock()
	revision, err := graph_store.CurrentAnalysisRevision(ctx, s.store)
	if err != nil {
		return nil, wrapBackendError("analysis_revision", err)
	}
	if !s.queryReady || !s.queryRevision.Equal(revision) {
		var options []traverse.EngineOption
		if s.queries != nil {
			options = append(options, traverse.WithMethodDispatchCache(s.queries.dispatch))
		}
		engine, buildErr := querycompose.NewEngine(ctx, s.store, options...)
		if buildErr != nil {
			return nil, buildErr
		}
		s.queryEngine = engine
		s.queryRevision = revision
		s.queryReady = true
	}
	return s.queryEngine, nil
}

// nodeInfo uses the canonical public node projection for every query surface.
func nodeInfo(n *basetypes.Node) toolscontract.NodeInfo {
	return queryprojection.NodeInfoFromNode(n)
}

// edgeInfo delegates every graph result to the canonical evidence projection.
func edgeInfo(e *basetypes.Edge) toolscontract.EdgeInfo {
	return queryprojection.EdgeInfoFromEdge(e)
}
func edgeMetaString(edge *basetypes.Edge, key string) string {
	if edge == nil || edge.Meta == nil {
		return ""
	}
	value, ok := edge.Meta[key].(string)
	if !ok {
		return ""
	}
	return value
}
func edgeMetaBool(edge *basetypes.Edge, key string) bool {
	if edge == nil || edge.Meta == nil {
		return false
	}
	value, ok := edge.Meta[key].(bool)
	return ok && value
}
func edgeMetaInt(edge *basetypes.Edge, key string) int {
	if edge == nil || edge.Meta == nil {
		return 0
	}
	return metadataInt(edge.Meta, key)
}

// metadataInt projects numeric metadata consistently for node and edge DTOs.
func metadataInt(meta map[string]any, key string) int {
	switch value := meta[key].(type) {
	case int:
		return value
	case int64:
		return int(value)
	case float64:
		return int(value)
	default:
		return 0
	}
}
func edgeInfos(edges []*basetypes.Edge, limit int, kinds map[basetypes.EdgeKind]bool) []toolscontract.EdgeInfo {
	if limit <= 0 {
		limit = defaultMaxEdges
	}
	out := make([]toolscontract.EdgeInfo, 0, min(len(edges), limit))
	for _, e := range edges {
		if e == nil {
			continue
		}
		if len(kinds) > 0 && !kinds[e.Kind] {
			continue
		}
		out = append(out, edgeInfo(e))
		if len(out) >= limit {
			break
		}
	}
	return out
}
func edgeKindSet(kinds []basetypes.EdgeKind) map[basetypes.EdgeKind]bool {
	if len(kinds) == 0 {
		return nil
	}
	out := make(map[basetypes.EdgeKind]bool, len(kinds))
	for _, k := range kinds {
		if k != "" {
			out[k] = true
		}
	}
	return out
}
func nodeKindSet(kinds []basetypes.NodeKind) map[basetypes.NodeKind]bool {
	if len(kinds) == 0 {
		return nil
	}
	out := make(map[basetypes.NodeKind]bool, len(kinds))
	for _, k := range kinds {
		if k != "" {
			out[k] = true
		}
	}
	return out
}
func (s *Service) resolveNodeSearch(ctx context.Context, query string, filter toolscontract.ScopeFilter) (*basetypes.Node, error) {
	if query == "" {
		return nil, toolscontract.ErrEmptyQuery
	}
	if basetypes.IsResolvedTarget(query) {
		return s.resolveNodeID(ctx, query, filter)
	}
	// A native ID can also be the spelling of a symbol. Prefer an existing ID,
	// and let a missing ID continue to text search on this mixed input.
	if _, err := basetypes.ParseNativeID(query); err == nil {
		node, err := readNode(ctx, s.store, query)
		if err != nil {
			return nil, err
		}
		if node != nil {
			if !nodeMatchesScopeFilter(node, filter) {
				return nil, toolscontract.ErrNodeNotFound
			}
			return node, nil
		}
	}
	resolution, err := s.ResolveSymbolCandidates(ctx, toolscontract.ResolveSymbolCandidatesRequest{
		Query: query, Scope: filter, Limit: toolscontract.DefaultSymbolCandidateLimit,
	})
	if err != nil {
		return nil, err
	}
	if resolution.Truncated || resolution.CandidateCount != 1 || len(resolution.Candidates) != 1 || !resolution.Candidates[0].ExactMatch {
		return nil, toolscontract.ErrNodeNotFound
	}
	node, err := readNode(ctx, s.store, resolution.Candidates[0].Node.ID)
	if err != nil {
		return nil, err
	}
	if node != nil {
		return node, nil
	}
	return nil, toolscontract.ErrNodeNotFound
}

// resolveNodeID handles fields that explicitly carry node IDs.
func (s *Service) resolveNodeID(ctx context.Context, id string, filter toolscontract.ScopeFilter) (*basetypes.Node, error) {
	if id == "" {
		return nil, toolscontract.ErrEmptyQuery
	}
	node, err := readNode(ctx, s.store, id)
	if err != nil {
		return nil, err
	}
	if !nodeMatchesScopeFilter(node, filter) {
		return nil, toolscontract.ErrNodeNotFound
	}
	return node, nil
}
func sortNodes(nodes []*basetypes.Node) {
	sort.SliceStable(nodes, func(i, j int) bool {
		if nodes[i] == nil || nodes[j] == nil {
			return nodes[j] != nil
		}
		return nodes[i].ID < nodes[j].ID
	})
}
func clampLimit(limit int) int {
	if limit <= 0 {
		return defaultLimit
	}
	return limit
}
func clampDepth(depth int) int {
	if depth <= 0 {
		return defaultMaxDepth
	}
	return depth
}

// callerContext returns cancellation when a context is supplied.
func callerContext(ctx context.Context) error {
	if ctx == nil {
		return nil
	}
	return ctx.Err()
}

var _ toolscontract.QueryService = (*Service)(nil)
var _ toolscontract.SearchService = (*Service)(nil)
var _ toolscontract.FileService = (*Service)(nil)
var _ toolscontract.GraphQueryService = (*Service)(nil)
var _ toolscontract.AnalysisService = (*Service)(nil)
var _ toolscontract.AuditService = (*Service)(nil)

// resolveCodeEntrypoints delegates to the shared entrypoint resolver.
func (s *Service) resolveCodeEntrypoints(ctx context.Context, req toolscontract.FindEntrypointsRequest) ([]toolscontract.EntrypointFinding, int, bool, error) {
	resolver := s.entrypointResolver
	if resolver == nil {
		resolver = entrypoint.NewResolver(s.store)
	}
	return resolver.Resolve(ctx, req)
}
