package query

import (
	"context"
	"sort"
	"sync"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/others/dataflow"
	toolscontract "github.com/winezer0/codeindex/tools/contract"
	fileops "github.com/winezer0/codeindex/tools/file"
	grepcode "github.com/winezer0/codeindex/tools/grep_code"
	searchcode "github.com/winezer0/codeindex/tools/search_code"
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
	store             graph_store.ContextReader
	flow              *dataflow.Engine
	codeSearcher      *searchcode.Searcher
	grepSearcher      *grepcode.Searcher
	fileService       *fileops.Service
	callPathMu        sync.Mutex
	dispatchProjector *graphquery.DispatchProjector
	dispatchRevision  int
	dispatchReady     bool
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
		store:        store,
		flow:         dataflow.New(store),
		codeSearcher: codeSearcher,
		grepSearcher: grepSearcher,
		fileService:  fileService,
	}, nil
}

func (s *Service) newCallPathTracer(ctx context.Context, policy graphquery.CallPathPolicy) (*graphquery.CallPathTracer, error) {
	var projectors []graphquery.ContextProjector
	if policy.IncludeRoutes {
		projectors = append(projectors, graphquery.NewContextRouteProjector(s.store))
	}
	if policy.IncludeDispatch {
		revision, err := s.store.EdgeIdentityRevisionsContext(ctx)
		if err != nil {
			return nil, wrapBackendError("edge_identity_revisions", err)
		}
		s.callPathMu.Lock()
		defer s.callPathMu.Unlock()
		if !s.dispatchReady || s.dispatchRevision != revision {
			dispatch, buildErr := graphquery.NewContextDispatchProjector(ctx, s.store)
			if buildErr != nil {
				return nil, buildErr
			}
			s.dispatchProjector = dispatch
			s.dispatchRevision = revision
			s.dispatchReady = true
		}
		projectors = append(projectors, s.dispatchProjector)
	}
	return graphquery.NewCallPathTracer(graphquery.NewContextGraphView(s.store, projectors...)), nil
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
		FilePath:    n.FilePath,
		StartLine:   n.StartLine,
		EndLine:     n.EndLine,
		Language:    n.Language,
		RepoPrefix:  n.RepoPrefix,
		WorkspaceID: n.WorkspaceID,
		ProjectID:   n.ProjectID,
	}
}

func edgeInfo(e *basetypes.Edge) toolscontract.EdgeInfo {
	if e == nil {
		return toolscontract.EdgeInfo{}
	}
	return toolscontract.EdgeInfo{
		From:       e.From,
		To:         e.To,
		Kind:       e.Kind,
		SourceFile: e.SourceFile,
		Line:       e.Line,
		Origin:     e.Origin,
		Tier:       e.ResolutionTier(),
		Via:        e.Via,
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

func (s *Service) resolveNode(ctx context.Context, query string) (*basetypes.Node, error) {
	if query == "" {
		return nil, toolscontract.ErrEmptyQuery
	}
	if n, err := readNode(ctx, s.store, query); err != nil {
		return nil, err
	} else if n != nil {
		return n, nil
	}
	if n, err := readNodeByQualName(ctx, s.store, query); err != nil {
		return nil, err
	} else if n != nil {
		return n, nil
	}
	if nodes, err := readNodesByName(ctx, s.store, query); err != nil {
		return nil, err
	} else if len(nodes) > 0 {
		sortNodes(nodes)
		return nodes[0], nil
	}
	if nodes, err := readNodesContaining(ctx, s.store, query, 1); err != nil {
		return nil, err
	} else if len(nodes) > 0 {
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
