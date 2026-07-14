package contracts3_test

import (
	"sync"
	"testing"

	"github.com/winezer0/codeindex/contracts3"
	"github.com/winezer0/codeindex/contracts3/matching"
	"github.com/winezer0/codeindex/contracts3/synthesis"
	"github.com/winezer0/parser/basetypes"
)

type memStore struct {
	mu    sync.Mutex
	nodes map[string]*basetypes.Node
	edges []*basetypes.Edge
}

func newStore() *memStore                     { return &memStore{nodes: map[string]*basetypes.Node{}} }
func (s *memStore) AddNode(n *basetypes.Node) { s.mu.Lock(); defer s.mu.Unlock(); s.nodes[n.ID] = n }
func (s *memStore) AddEdge(e *basetypes.Edge) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.edges = append(s.edges, e)
}
func (s *memStore) GetNode(id string) *basetypes.Node    { return s.nodes[id] }
func (s *memStore) GetOutEdges(string) []*basetypes.Edge { return nil }
func (s *memStore) AllNodes() []*basetypes.Node {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []*basetypes.Node
	for _, n := range s.nodes {
		out = append(out, n)
	}
	return out
}
func (s *memStore) AllEdges() []*basetypes.Edge { return s.edges }

type ga struct{ s *memStore }

func (a *ga) AddNode(n *basetypes.Node)               { a.s.AddNode(n) }
func (a *ga) AddEdge(e *basetypes.Edge)               { a.s.AddEdge(e) }
func (a *ga) GetNode(id string) *basetypes.Node       { return a.s.GetNode(id) }
func (a *ga) GetOutEdges(id string) []*basetypes.Edge { return a.s.GetOutEdges(id) }
func (a *ga) AllNodes() []*basetypes.Node             { return a.s.AllNodes() }
func (a *ga) AllEdges() []*basetypes.Edge             { return a.s.AllEdges() }

func TestSynthesis(t *testing.T) {
	s := newStore()
	s.AddNode(&basetypes.Node{ID: "app.go", Kind: basetypes.KindFile, Name: "app.go", FilePath: "app.go", Language: "go"})
	s.AddNode(&basetypes.Node{ID: "fn", Kind: basetypes.KindFunction, Name: "H", FilePath: "app.go", Language: "go", StartLine: 10})
	s.AddNode(&basetypes.Node{ID: "evt", Kind: basetypes.KindEvent, Name: "/users", FilePath: "app.go", Language: "go", StartLine: 11,
		Meta: map[string]any{"event_kind": "route", "path": "/users", "http_method": "GET", "framework": "gin", "contract_id": "http::GET::/users"},
	})
	s.AddEdge(&basetypes.Edge{From: "fn", To: "evt", Kind: basetypes.EdgeEmits, SourceFile: "app.go", Line: 11})

	n := synthesis.Synthesize(&ga{s: s}, "app.go")
	if n == 0 {
		t.Fatal("no contract")
	}
	if s.GetNode("http::GET::/users") == nil {
		t.Fatal("contract node missing")
	}
}

func TestMatch(t *testing.T) {
	reg := contracts3.NewRegistry()
	reg.Add(contracts3.Contract{ID: "http::GET::/api", Type: contracts3.ContractHTTP, Role: contracts3.RoleProvider,
		SymbolID: "srv", FilePath: "srv.go", Meta: map[string]any{"method": "GET", "path": "/api"}})
	reg.Add(contracts3.Contract{ID: "http::GET::/api", Type: contracts3.ContractHTTP, Role: contracts3.RoleConsumer,
		SymbolID: "cli", FilePath: "cli.go", Meta: map[string]any{"method": "GET", "path": "/api"}})
	reg.Add(contracts3.Contract{ID: "http::POST::/api", Type: contracts3.ContractHTTP, Role: contracts3.RoleProvider,
		SymbolID: "srv2", FilePath: "srv.go", Meta: map[string]any{"method": "POST", "path": "/api"}})

	r := matching.Match(reg)
	if len(r.Matched) != 1 {
		t.Fatalf("want 1 match, got %d", len(r.Matched))
	}
	if len(r.OrphanProviders) != 1 {
		t.Fatalf("want 1 orphan, got %d", len(r.OrphanProviders))
	}
}

// TestMatch_RPCCrossType 验证 gRPC 与 Thrift 跨类型配对。
func TestMatch_RPCCrossType(t *testing.T) {
	reg := contracts3.NewRegistry()
	reg.Add(contracts3.Contract{ID: "grpc::GetUser", Type: contracts3.ContractGRPC, Role: contracts3.RoleProvider,
		RepoPrefix: "myapp", Meta: map[string]any{"service": "UserService", "method": "GetUser"}})
	reg.Add(contracts3.Contract{ID: "thrift::GetUser", Type: contracts3.ContractThrift, Role: contracts3.RoleConsumer,
		RepoPrefix: "myapp", Meta: map[string]any{"service": "UserService", "method": "GetUser"}})

	r := matching.Match(reg)
	if len(r.Matched) != 1 {
		t.Fatalf("matched = %d, want 1 (gRPC/Thrift cross-type)", len(r.Matched))
	}
}

// TestMatch_WorkspaceIsolation 验证工作空间隔离。
func TestMatch_WorkspaceIsolation(t *testing.T) {
	reg := contracts3.NewRegistry()
	reg.Add(contracts3.Contract{ID: "http-provider-app1", Type: contracts3.ContractHTTP, Role: contracts3.RoleProvider,
		RepoPrefix: "app1", Meta: map[string]any{"method": "GET", "path": "/users"}})
	reg.Add(contracts3.Contract{ID: "http-consumer-app2", Type: contracts3.ContractHTTP, Role: contracts3.RoleConsumer,
		RepoPrefix: "app2", Meta: map[string]any{"method": "GET", "path": "/users"}})

	r := matching.Match(reg)
	if len(r.Matched) != 0 {
		t.Errorf("matched = %d, want 0 (different workspaces)", len(r.Matched))
	}
	if len(r.OrphanProviders) != 1 {
		t.Errorf("orphan providers = %d, want 1", len(r.OrphanProviders))
	}
}

// TestMatch_CrossProject 验证跨项目匹配。
func TestMatch_CrossProject(t *testing.T) {
	reg := contracts3.NewRegistry()
	reg.Add(contracts3.Contract{ID: "http-provider-proj1", Type: contracts3.ContractHTTP, Role: contracts3.RoleProvider,
		WorkspaceID: "myapp", ProjectID: "project-a",
		Meta: map[string]any{"method": "GET", "path": "/users"}})
	reg.Add(contracts3.Contract{ID: "http-consumer-proj2", Type: contracts3.ContractHTTP, Role: contracts3.RoleConsumer,
		WorkspaceID: "myapp", ProjectID: "project-b",
		Meta: map[string]any{"method": "GET", "path": "/users"}})

	r := matching.Match(reg)
	// Different projects should not match
	if len(r.Matched) != 0 {
		t.Errorf("matched = %d, want 0 (different projects)", len(r.Matched))
	}
}
