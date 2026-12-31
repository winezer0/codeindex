package httpfixture

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/graphview"
)

// NativeRouteGraph preserves route fixtures at the native storage boundary.
func NativeRouteGraph(ctx context.Context, nodes []*graphview.Node, edges []*graphview.Relation) (*graph_memory.Graph, error) {
	graph := graph_memory.New()
	for _, node := range nodes {
		if err := graph.AddNodeContext(ctx, &basetypes.Node{
			ID: node.ID, Name: node.Name, QualName: node.QualName, Kind: basetypes.NodeKind(node.Kind),
			FilePath: node.FilePath, StartLine: node.StartLine, EndLine: node.EndLine,
			Language: node.Language, PkgName: node.Package, ModuleClass: node.ModuleClass,
			WorkspaceID: node.WorkspaceID, RepoPrefix: node.RepoPrefix, ProjectID: node.ProjectID, ScopeID: node.ScopeID,
		}); err != nil {
			return nil, err
		}
	}
	for _, edge := range edges {
		if err := graph.AddEdgeContext(ctx, &basetypes.Edge{
			From: edge.From, To: edge.To, Kind: basetypes.EdgeKind(edge.Kind),
			SourceFile: edge.FilePath, Line: edge.Line, SourceCol: edge.SourceCol, Origin: edge.Origin,
			ResolutionState: edge.TargetResolutionState,
		}); err != nil {
			return nil, err
		}
	}
	return graph, nil
}

// AssertClosedQueryOwner verifies that a retired workspace cannot admit another query.
func AssertClosedQueryOwner(t *testing.T, session *codequery.Session) {
	t.Helper()
	err := session.WithService(context.Background(), func(*codequery.Service) error { return nil })
	if !errors.Is(err, codequery.ErrSessionClosed) {
		t.Fatalf("retired query owner=%v", err)
	}
}

type WebCatalogSource struct{ Reader graph_store.ContextReader }

// WithContextReadSession supplies the public service with the test reader's actual capabilities.
func (s WebCatalogSource) WithContextReadSession(ctx context.Context, fn func(graph_store.ContextReader) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return fn(s.Reader)
}

var TestNodes = []*graphview.Node{
	{ID: "n1", Name: "main", QualName: "app.main", Kind: "function", FilePath: "main.go", StartLine: 3, EndLine: 7, Language: "go", SourceCode: "func main() {}"},
	{ID: "n2", Name: "exec", QualName: "os.exec", Kind: "method", FilePath: "exec.go", StartLine: 9, EndLine: 12, Language: "go"},
	{ID: "n3", Name: "API", QualName: "api.API", Kind: "contract", FilePath: "api.go", StartLine: 1, Language: "go"},
}

var TestFileNodes = []*graphview.Node{
	{ID: "file-main", Name: "main.go", Kind: "file", FilePath: "main.go", Language: "go"},
	{ID: "file-exec", Name: "exec.go", Kind: "file", FilePath: "exec.go", Language: "go"},
	{ID: "file-api", Name: "api.go", Kind: "file", FilePath: "api.go", Language: "go"},
}

var TestEdges = []*graphview.Relation{
	{From: "n1", To: "n2", Kind: "calls", FilePath: "main.go", Line: 5, Origin: basetypes.OriginASTResolved, State: querypolicy.StateResolved},
	{From: "n1", To: "n2", Kind: "value_flow", FilePath: "main.go", Line: 4},
}

type UnresolvedGraphProvider struct {
	RouteProvider
}

func (*UnresolvedGraphProvider) EdgesByKind(_ context.Context, kind string, _ int) ([]*graphview.Relation, error) {
	if kind != string(basetypes.EdgeDependsOnModule) {
		return nil, nil
	}
	unresolvedID := (basetypes.ToNode{
		NodeKind: basetypes.KindModule, PkgName: "gopkg.in/yaml.v3", Language: basetypes.LanguageGo,
	}).InitToNodeID()
	return []*graphview.Relation{{
		From: "n1", To: unresolvedID, Kind: kind, State: querypolicy.StateUnresolved,
		CandidateNodeIDs: []string{"module-a", "module-b"},
		CandidateEvidence: []basetypes.CandidateEvidence{{CandidateID: "module-a", Supports: []basetypes.CandidateSupport{{
			MatchType: basetypes.CandidateMatchModuleIdentity,
			Reason:    "same_scope_identity_ambiguous",
		}}}},
	}}, nil
}

type RouteProvider struct {
	Err         error
	StatsValue  *toolscontract.GraphStats
	StatsQuery  toolscontract.StatsQuery
	ImportQuery toolscontract.ImportBindingQuery
	ImportErr   error
	graphMu     sync.Mutex
	graph       *graph_memory.Graph
}

type DepthRouteProvider struct {
	RouteProvider
}

type RouteProjectionProvider struct {
	RouteProvider
}

func (p *RouteProjectionProvider) WithContextReadSession(ctx context.Context, fn func(graph_store.ContextReader) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	graph := graph_memory.New()
	for _, node := range TestNodes {
		meta := map[string]any(nil)
		if node.ID == "n3" {
			meta = map[string]any{basetypes.MetaContractType: basetypes.ContractHTTP}
		}
		if err := graph.AddNodeContext(ctx, &basetypes.Node{ID: node.ID, Name: node.Name, QualName: node.QualName, Kind: basetypes.NodeKind(node.Kind), FilePath: node.FilePath, Language: node.Language, Meta: meta}); err != nil {
			return err
		}
	}
	if err := graph.AddEdgeContext(ctx, &basetypes.Edge{From: "n1", To: "n3", Kind: basetypes.EdgeProvides, Origin: basetypes.OriginASTResolved}); err != nil {
		return err
	}
	for _, edge := range TestEdges {
		if err := graph.AddEdgeContext(ctx, &basetypes.Edge{From: edge.From, To: edge.To, Kind: basetypes.EdgeKind(edge.Kind), SourceFile: edge.FilePath, Line: edge.Line, Origin: edge.Origin}); err != nil {
			return err
		}
	}
	return fn(graph)
}

func (p *DepthRouteProvider) WithContextReadSession(ctx context.Context, fn func(graph_store.ContextReader) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	graph, err := NativeRouteGraph(ctx, TestNodes, append(slices.Clone(TestEdges), &graphview.Relation{From: "n2", To: "n3", Kind: string(basetypes.EdgeCalls), FilePath: "exec.go", Line: 11}))
	if err != nil {
		return err
	}
	return fn(graph)
}

func (p *RouteProvider) WithContextReadSession(ctx context.Context, fn func(graph_store.ContextReader) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if p.Err != nil {
		return p.Err
	}
	graph, err := p.routeGraph(ctx)
	if err != nil {
		return err
	}
	return graph.WithContextReadSession(ctx, fn)
}

// routeGraph keeps the fixture's published graph identity stable across read leases.
func (p *RouteProvider) routeGraph(ctx context.Context) (*graph_memory.Graph, error) {
	p.graphMu.Lock()
	defer p.graphMu.Unlock()
	if p.graph == nil {
		graph, err := NativeRouteGraph(ctx, TestNodes, TestEdges)
		if err != nil {
			return nil, err
		}
		p.graph = graph
	}
	return p.graph, nil
}

func (*RouteProvider) GetSource(context.Context, string, int, int) (string, error) {
	return "", toolscontract.ErrCapabilityUnavailable
}

func (p *RouteProvider) Stats(_ context.Context, query toolscontract.StatsQuery) (*toolscontract.GraphStats, error) {
	p.StatsQuery = query
	if p.StatsValue != nil {
		return p.StatsValue, nil
	}
	return &toolscontract.GraphStats{
		TotalNodes: 3, TotalEdges: 2, FileCount: 3,
		NodeKinds: map[string]int{"function": 1, "method": 1, "contract": 1},
		Languages: map[string]int{"go": 3},
	}, nil
}

type FailingHotspotSource struct{}

// WithContextReadSession fails acquisition before any native hotspot query can run.
func (FailingHotspotSource) WithContextReadSession(context.Context, func(graph_store.ContextReader) error) error {
	return errors.New("hotspot query failed")
}

func (*RouteProvider) NodesByKind(_ context.Context, kind string, _ int) ([]*graphview.Node, error) {
	var result []*graphview.Node
	for _, node := range TestNodes {
		if node.Kind == kind {
			result = append(result, node)
		}
	}
	return result, nil
}

func (p *RouteProvider) EdgesByKind(_ context.Context, kind string, _ int) ([]*graphview.Relation, error) {
	if p.Err != nil {
		return nil, p.Err
	}
	if basetypes.IsProjectionEdge(basetypes.EdgeKind(kind)) {
		return nil, errors.New("projection edges are query-time only")
	}
	var result []*graphview.Relation
	for _, edge := range TestEdges {
		if edge.Kind == kind {
			result = append(result, edge)
		}
	}
	return result, nil
}

func (*RouteProvider) FileNodes(context.Context, string) ([]*graphview.Node, error) {
	return append(append([]*graphview.Node{}, TestFileNodes...), TestNodes...), nil
}

func (p *RouteProvider) ListImportBindings(_ context.Context, query toolscontract.ImportBindingQuery) ([]toolscontract.ImportBinding, error) {
	p.ImportQuery = query
	if p.ImportErr != nil {
		return nil, p.ImportErr
	}
	return []toolscontract.ImportBinding{{
		WorkspaceID: query.WorkspaceID, RepoPrefix: query.RepoPrefix,
		ProjectID: query.ProjectID, ScopeID: query.ScopeID,
		FilePath: query.FilePath, Language: basetypes.LanguageGo, ImportPath: "os/exec", LocalName: "exec",
		BindingKind: basetypes.ImportBindingKindPackage, StartLine: 3, StartCol: 1,
		ResolutionSource: basetypes.ImportBindingSourceGoPackages, Origin: basetypes.OriginASTResolved,
		ModuleClass: basetypes.ModuleStandardLibrary, ResolutionState: basetypes.ResolutionExternal,
	}}, nil
}

func (p *RouteProvider) ListImportBindingPage(_ context.Context, query toolscontract.ImportBindingQuery) (toolscontract.ImportBindingPage, error) {
	items, err := p.ListImportBindings(context.Background(), query)
	files := []toolscontract.ImportBindingFileGroup{}
	if len(items) > 0 {
		files = append(files, toolscontract.ImportBindingFileGroup{Identity: "test-file", WorkspaceID: items[0].WorkspaceID, RepoPrefix: items[0].RepoPrefix, ProjectID: items[0].ProjectID, ScopeID: items[0].ScopeID, FilePath: items[0].FilePath, BindingCount: len(items), Units: []toolscontract.ImportBindingUnitGroup{{Identity: "test-unit", BindingCount: len(items), Bindings: items}}})
	}
	return toolscontract.ImportBindingPage{Files: files, TotalFiles: len(files), TotalBindings: len(items)}, err
}

func (*RouteProvider) Close() error { return nil }

func Serve(handler http.Handler, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	return res
}

func Contains(values []string, want string) bool {
	for _, value := range values {
		if strings.EqualFold(value, want) {
			return true
		}
	}
	return false
}

func DecodeBody(t *testing.T, res *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var value map[string]any
	if err := json.Unmarshal(res.Body.Bytes(), &value); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return value
}
