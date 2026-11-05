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
	"github.com/winezer0/codeindex/graph/graphquery/flowresult"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/codeindex/tools/entrypoint"
	"github.com/winezer0/codeindex/tools/fileops"
	"github.com/winezer0/codeindex/tools/grepcode"
	"github.com/winezer0/codeindex/tools/searchcode"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/graphcopy"
)

var ()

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
	entrypointResolver *entrypoint.Resolver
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
	parameterKind, _ := n.Meta[basetypes.MetaParameterKind].(string)
	referenceMode, _ := n.Meta[basetypes.MetaReferenceMode].(string)
	parameterSourceName, _ := n.Meta[basetypes.MetaParameterSourceName].(string)
	variadic, _ := n.Meta[basetypes.MetaVariadic].(bool)
	receiverBinding, _ := n.Meta[basetypes.MetaReceiverBinding].(string)
	return toolscontract.NodeInfo{
		ReferenceMode:       referenceMode,
		ReceiverBinding:     receiverBinding,
		ParameterPosition:   metadataInt(n.Meta, basetypes.MetaPosition),
		ParameterKind:       parameterKind,
		ParameterSourceName: parameterSourceName,
		Variadic:            variadic,
		ModuleClass:         n.ModuleClass,
		ID:                  n.ID,
		Kind:                n.Kind,
		Name:                n.Name,
		QualName:            n.QualName,
		Package:             n.PkgName,
		FilePath:            n.FilePath,
		StartLine:           n.StartLine,
		EndLine:             n.EndLine,
		Language:            n.Language,
		RepoPrefix:          n.RepoPrefix,
		WorkspaceID:         n.WorkspaceID,
		ProjectID:           n.ProjectID,
		ScopeID:             n.ScopeID,
	}
}
func edgeInfo(e *basetypes.Edge) toolscontract.EdgeInfo {
	if e == nil {
		return toolscontract.EdgeInfo{}
	}
	fact := basetypes.DataflowFactFromEdge(e)
	framework, _ := basetypes.FrameworkBindingFromMeta(e.Meta)
	candidate, _ := e.Meta[basetypes.MetaCandidate].(bool)
	result := toolscontract.EdgeInfo{
		Meta:              graphcopy.CloneMeta(e.Meta),
		Candidate:         candidate,
		CandidateStatus:   edgeMetaString(e, basetypes.MetaCandidateStatus),
		CallReceiverMode:  edgeMetaString(e, basetypes.MetaCallReceiverMode),
		From:              e.From,
		To:                e.To,
		Kind:              e.Kind,
		SourceFile:        e.SourceFile,
		Line:              e.Line,
		SourceCol:         e.SourceCol,
		ArgIndex:          fact.ArgIndex,
		HasArgIndex:       fact.HasArgIndex,
		ReturnPosition:    fact.ReturnIndex,
		HasReturnPosition: fact.HasReturnIndex,
		CallSiteID:        fact.CallSiteID,
		OccurrenceID:      fact.OccurrenceID,
		CallerCallable:    fact.CallerCallable,
		Origin:            e.Origin,
		Vias:              append([]string(nil), e.Vias...),
		Confidence:        flowresult.EffectiveEdgeConfidence(e),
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
		FactOrigin:        edgeMetaString(e, basetypes.MetaFactOrigin),
		AnalysisRevision:  edgeMetaString(e, basetypes.MetaAnalysisRevision),
	}
	result.SetFrameworkBinding(framework)
	return result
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
	hits, err := s.SearchSymbols(ctx, toolscontract.SearchSymbolsRequest{
		Query: query, Limit: defaultLimit, WorkspaceID: filter.WorkspaceID, RepoPrefix: filter.RepoPrefix,
		ProjectID: filter.ProjectID, ScopeID: filter.ScopeID, Package: filter.Package, Language: filter.Language,
	})
	if err != nil {
		return nil, err
	}
	for _, hit := range hits {
		if hit.Recommended {
			return readNode(ctx, s.store, hit.Node.ID)
		}
	}
	if len(hits) > 0 {
		return readNode(ctx, s.store, hits[0].Node.ID)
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
