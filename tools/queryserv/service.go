package queryserv

import (
	"context"
	"sort"
	"sync"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/graph/graphquery/callpath"
	querycompose "github.com/winezer0/codeindex/graph/graphquery/compose"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/codeindex/others/dataflow"
	"github.com/winezer0/codeindex/tools/entrypoint"
	"github.com/winezer0/codeindex/tools/fileops"
	"github.com/winezer0/codeindex/tools/grepcode"
	"github.com/winezer0/codeindex/tools/searchcode"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

var ()

const (
	defaultLimit    = 20
	defaultMaxEdges = 80
	defaultMaxDepth = 6
)

// Service 提供基于数据库图产物的查询核心实现。
type Service struct {
	store              graph_store.ContextReader
	entrypointResolver *entrypoint.Resolver
	flow               *dataflow.Engine
	codeSearcher       *searchcode.Searcher
	grepSearcher       *grepcode.Searcher
	fileService        *fileops.Service
	callPathMu         sync.Mutex
	queryEngine        *graphquery.QueryEngine
	queryRevision      analysiscontract.Revision
	queryReady         bool
}

// NewService creates the protocol-neutral query service.
//
// 入参：
//   - store：已完成索引后的图数据库或内存图产物。
//
// 返回值：
//   - *Service：可用于执行查询技能的服务对象。
//   - error：store 为空时返回错误。
func NewService(store graph_store.ContextReader) (*Service, error) {
	return NewServiceWithRoot(store, "")
}

// NewServiceWithRoot creates a query service with an optional raw-search root.
func NewServiceWithRoot(store graph_store.ContextReader, root string) (*Service, error) {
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
		store:              store,
		entrypointResolver: entrypoint.NewResolver(store),
		flow:               dataflow.New(store),
		codeSearcher:       codeSearcher,
		grepSearcher:       grepSearcher,
		fileService:        fileService,
	}, nil
}
func (s *Service) newCallPathTracer(ctx context.Context) (*callpath.Tracer, error) {
	engine, err := s.graphQueryEngine(ctx)
	if err != nil {
		return nil, err
	}
	return callpath.NewTracer(engine.Traverse), nil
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
		engine, buildErr := querycompose.NewEngine(ctx, s.store)
		if buildErr != nil {
			return nil, buildErr
		}
		s.queryEngine = engine
		s.queryRevision = revision
		s.queryReady = true
	}
	return s.queryEngine, nil
}
func nodeInfo(n *basetypes.Node) toolscontract.NodeInfo {
	if n == nil {
		return toolscontract.NodeInfo{}
	}
	return toolscontract.NodeInfo{
		ID:          n.ID,
		Kind:        n.Kind,
		Name:        n.Name,
		QualName:    n.QualName,
		Package:     n.PkgName,
		FilePath:    n.FilePath,
		StartLine:   n.StartLine,
		EndLine:     n.EndLine,
		Language:    n.Language,
		RepoPrefix:  n.RepoPrefix,
		WorkspaceID: n.WorkspaceID,
		ProjectID:   n.ProjectID,
		ScopeID:     n.ScopeID,
	}
}
func edgeInfo(e *basetypes.Edge) toolscontract.EdgeInfo {
	if e == nil {
		return toolscontract.EdgeInfo{}
	}
	return toolscontract.EdgeInfo{
		From:              e.From,
		To:                e.To,
		Kind:              e.Kind,
		SourceFile:        e.SourceFile,
		Line:              e.Line,
		Origin:            e.Origin,
		Vias:              append([]string(nil), e.Vias...),
		Confidence:        callpath.EffectiveCallEdgeConfidence(e),
		ConfidenceSource:  toolscontract.ConfidenceSourceOriginPolicy,
		SemanticSource:    edgeMetaString(e, basetypes.MetaSemanticSource),
		ResolverReason:    edgeMetaString(e, basetypes.MetaResolverReason),
		Speculative:       e.Origin == basetypes.OriginSpeculative,
		ResolutionState:   string(traverse.ResolutionStateOf(e)),
		CandidateNodeIDs:  traverse.ExplicitCandidateNodeIDsFromEdge(e),
		CandidateEvidence: traverse.CandidateEvidenceFromEdge(e),
		CandidateCount:    edgeMetaInt(e, basetypes.MetaCandidateCount),
		DynamicMechanism:  edgeMetaString(e, basetypes.MetaDynamicMechanism),
		DynamicExpression: edgeMetaString(e, basetypes.MetaDynamicExpression),
		DynamicKey:        edgeMetaString(e, basetypes.MetaDynKey),
		DynamicKeyKind:    edgeMetaString(e, basetypes.MetaDynamicKeyKind),
		DynamicReceiver:   edgeMetaString(e, basetypes.MetaDynReceiver),
	}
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
	switch value := edge.Meta[key].(type) {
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
func (s *Service) resolveNodeWithFilter(ctx context.Context, query string, filter toolscontract.ScopeFilter) (*basetypes.Node, error) {
	if query == "" {
		return nil, toolscontract.ErrEmptyQuery
	}
	if n, err := readNode(ctx, s.store, query); err != nil {
		return nil, err
	} else if n != nil {
		if nodeMatchesScopeFilter(n, filter) {
			return n, nil
		}
		return nil, toolscontract.ErrNodeNotFound
	}
	nodes, err := readScopedTextNodes(ctx, s.store, query, filter)
	if err != nil {
		return nil, err
	}
	for _, node := range nodes {
		if node != nil && node.QualName == query {
			return node, nil
		}
	}
	for _, node := range nodes {
		if node != nil && node.Name == query {
			return node, nil
		}
	}
	if len(nodes) > 0 {
		return nodes[0], nil
	}
	return nil, toolscontract.ErrNodeNotFound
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
