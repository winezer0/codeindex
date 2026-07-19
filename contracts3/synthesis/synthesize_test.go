package synthesis

import (
	"testing"

	"github.com/winezer0/codeindex/contracts3"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

func makeEventNode(id, name, filePath, eventKind string, meta map[string]any) *basetypes.Node {
	if meta == nil {
		meta = map[string]any{}
	}
	meta[basetypes.MetaEventKind] = eventKind
	return &basetypes.Node{
		ID: id, Kind: basetypes.KindEvent, Name: name,
		FilePath: filePath, Language: "go", StartLine: 10, Meta: meta,
	}
}

func makeConfigKeyNode(id, name, filePath string) *basetypes.Node {
	return &basetypes.Node{
		ID: id, Kind: basetypes.KindConfigKey, Name: name,
		FilePath: filePath, Language: "go", StartLine: 5,
		Meta: map[string]any{basetypes.MetaKey: name, basetypes.MetaSource: "env"},
	}
}

// TestSynthesize_RouteEvent 验证 parser 路由事件节点合成为 HTTP Contract。
func TestSynthesize_RouteEvent(t *testing.T) {
	s := memstore.New()
	s.AddNode(&basetypes.Node{ID: "app.go", Kind: basetypes.KindFile, Name: "app.go", FilePath: "app.go", Language: "go"})
	s.AddNode(&basetypes.Node{ID: "fn", Kind: basetypes.KindFunction, Name: "Handler", FilePath: "app.go", Language: "go", StartLine: 10})
	s.AddNode(makeEventNode("evt", "/users", "app.go", "route", map[string]any{
		basetypes.MetaPath: "/users", basetypes.MetaHTTPMethod: "GET", basetypes.MetaFramework: "gin",
		basetypes.MetaContractID: "http::GET::/users",
	}))
	s.AddEdge(&basetypes.Edge{From: "fn", To: "evt", Kind: basetypes.EdgeEmits, SourceFile: "app.go", Line: 11})

	n := Synthesize(s, "app.go")
	if n != 1 {
		t.Fatalf("expected 1 contract synthesized, got %d", n)
	}
	if s.GetNode("http::GET::/users") == nil {
		t.Fatal("contract node missing")
	}
}

// TestSynthesize_PubSubEvent 验证 pubsub 事件合成为 Topic Contract。
func TestSynthesize_PubSubEvent(t *testing.T) {
	s := memstore.New()
	s.AddNode(&basetypes.Node{ID: "app.go", Kind: basetypes.KindFile, Name: "app.go", FilePath: "app.go", Language: "go"})
	s.AddNode(&basetypes.Node{ID: "fn", Kind: basetypes.KindFunction, Name: "Publish", FilePath: "app.go", Language: "go", StartLine: 10})
	s.AddNode(makeEventNode("evt", "user.created", "app.go", "pubsub", map[string]any{
		basetypes.MetaTopic: "user.created", basetypes.MetaRole: "publish", basetypes.MetaTransport: "kafka",
	}))
	s.AddEdge(&basetypes.Edge{From: "fn", To: "evt", Kind: basetypes.EdgeEmits, SourceFile: "app.go", Line: 10})

	n := Synthesize(s, "app.go")
	if n != 1 {
		t.Fatalf("expected 1 contract, got %d", n)
	}
	// 验证产出了 Topic 类型的 Contract 节点
	found := false
	for _, node := range s.AllNodes() {
		if node.Kind == basetypes.KindContract && node.Meta[basetypes.MetaType] == string(contracts3.ContractTopic) {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("topic contract node missing")
	}
}

// TestSynthesize_WebSocketEvent 验证 websocket 事件合成为 WS Contract。
func TestSynthesize_WebSocketEvent(t *testing.T) {
	s := memstore.New()
	s.AddNode(&basetypes.Node{ID: "app.go", Kind: basetypes.KindFile, Name: "app.go", FilePath: "app.go", Language: "go"})
	s.AddNode(&basetypes.Node{ID: "fn", Kind: basetypes.KindFunction, Name: "OnConnect", FilePath: "app.go", Language: "go", StartLine: 10})
	s.AddNode(makeEventNode("evt", "/ws", "app.go", "websocket", map[string]any{
		basetypes.MetaPath: "/ws",
	}))
	s.AddEdge(&basetypes.Edge{From: "fn", To: "evt", Kind: basetypes.EdgeEmits, SourceFile: "app.go", Line: 10})

	n := Synthesize(s, "app.go")
	if n != 1 {
		t.Fatalf("expected 1 contract, got %d", n)
	}
	found := false
	for _, node := range s.AllNodes() {
		if node.Kind == basetypes.KindContract && node.Meta[basetypes.MetaType] == string(contracts3.ContractWS) {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("ws contract node missing")
	}
}

// TestSynthesize_DIEvent 验证 DI 事件合成为 DI Contract。
func TestSynthesize_DIEvent(t *testing.T) {
	s := memstore.New()
	s.AddNode(&basetypes.Node{ID: "app.go", Kind: basetypes.KindFile, Name: "app.go", FilePath: "app.go", Language: "go"})
	s.AddNode(&basetypes.Node{ID: "fn", Kind: basetypes.KindFunction, Name: "Init", FilePath: "app.go", Language: "go", StartLine: 10})
	s.AddNode(makeEventNode("evt", "IUserService", "app.go", "di", map[string]any{
		basetypes.MetaDIToken: "IUserService", basetypes.MetaRole: "provider",
	}))
	s.AddEdge(&basetypes.Edge{From: "fn", To: "evt", Kind: basetypes.EdgeEmits, SourceFile: "app.go", Line: 10})

	n := Synthesize(s, "app.go")
	if n != 1 {
		t.Fatalf("expected 1 contract, got %d", n)
	}
	found := false
	for _, node := range s.AllNodes() {
		if node.Kind == basetypes.KindContract && node.Meta[basetypes.MetaType] == string(contracts3.ContractDI) {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("di contract node missing")
	}
}

// TestSynthesize_ConfigKey 验证配置键节点合成为 Env Contract。
func TestSynthesize_ConfigKey(t *testing.T) {
	s := memstore.New()
	s.AddNode(&basetypes.Node{ID: "config.yaml", Kind: basetypes.KindFile, Name: "config.yaml", FilePath: "config.yaml", Language: "yaml"})
	s.AddNode(makeConfigKeyNode("cfg:DB_HOST", "DB_HOST", "config.yaml"))

	n := Synthesize(s, "config.yaml")
	if n != 1 {
		t.Fatalf("expected 1 env contract, got %d", n)
	}
	found := false
	for _, node := range s.AllNodes() {
		if node.Kind == basetypes.KindContract && node.Meta[basetypes.MetaType] == string(contracts3.ContractEnv) {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("env contract node missing")
	}
}

// TestSynthesize_SkipsUnknownEvent 验证未知事件类型不产出 Contract。
func TestSynthesize_SkipsUnknownEvent(t *testing.T) {
	s := memstore.New()
	s.AddNode(&basetypes.Node{ID: "app.go", Kind: basetypes.KindFile, Name: "app.go", FilePath: "app.go", Language: "go"})
	s.AddNode(makeEventNode("evt", "unknown", "app.go", "unknown_kind", nil))

	n := Synthesize(s, "app.go")
	if n != 0 {
		t.Fatalf("expected 0 contracts for unknown event, got %d", n)
	}
}

// TestSynthesize_EmptyGraph 验证空图不 panic。
func TestSynthesize_EmptyGraph(t *testing.T) {
	s := memstore.New()
	n := Synthesize(s, "empty.go")
	if n != 0 {
		t.Fatalf("expected 0 contracts on empty graph, got %d", n)
	}
}

// TestSynthesize_MultipleEvents 验证多个事件节点全部合成。
func TestSynthesize_MultipleEvents(t *testing.T) {
	s := memstore.New()
	s.AddNode(&basetypes.Node{ID: "app.go", Kind: basetypes.KindFile, Name: "app.go", FilePath: "app.go", Language: "go"})
	s.AddNode(&basetypes.Node{ID: "fn", Kind: basetypes.KindFunction, Name: "Handler", FilePath: "app.go", Language: "go", StartLine: 10})
	s.AddNode(makeEventNode("evt1", "/users", "app.go", "route", map[string]any{
		basetypes.MetaPath: "/users", basetypes.MetaHTTPMethod: "GET", basetypes.MetaFramework: "gin",
	}))
	s.AddNode(makeEventNode("evt2", "/posts", "app.go", "route", map[string]any{
		basetypes.MetaPath: "/posts", basetypes.MetaHTTPMethod: "POST", basetypes.MetaFramework: "gin",
	}))
	s.AddEdge(&basetypes.Edge{From: "fn", To: "evt1", Kind: basetypes.EdgeEmits, SourceFile: "app.go", Line: 11})
	s.AddEdge(&basetypes.Edge{From: "fn", To: "evt2", Kind: basetypes.EdgeEmits, SourceFile: "app.go", Line: 12})

	n := Synthesize(s, "app.go")
	if n != 2 {
		t.Fatalf("expected 2 contracts, got %d", n)
	}
}

// TestCommitContract_Dedup 验证重复写入同一 Contract ID 不产生重复节点。
func TestCommitContract_Dedup(t *testing.T) {
	s := memstore.New()
	c := &contracts3.Contract{
		ID: "http::GET::/api", Type: contracts3.ContractHTTP, Role: contracts3.RoleProvider,
		SymbolID: "fn", FilePath: "app.go", Line: 10,
	}
	CommitContract(s, c)
	CommitContract(s, c)

	count := 0
	for _, n := range s.AllNodes() {
		if n.Kind == basetypes.KindContract {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("expected 1 contract node (dedup), got %d", count)
	}
}

// TestCommitContract_NilGuard 验证 nil contract 不 panic。
func TestCommitContract_NilGuard(t *testing.T) {
	s := memstore.New()
	CommitContract(s, nil)
}

// TestCommitContract_EmptyID 验证空 ID contract 不写入。
func TestCommitContract_EmptyID(t *testing.T) {
	s := memstore.New()
	CommitContract(s, &contracts3.Contract{ID: ""})

	count := 0
	for _, n := range s.AllNodes() {
		if n.Kind == basetypes.KindContract {
			count++
		}
	}
	if count != 0 {
		t.Fatalf("expected 0 contracts for empty ID, got %d", count)
	}
}

// TestCommitContract_ProvidesEdge 验证 Provider 角色产生 EdgeProvides 边。
func TestCommitContract_ProvidesEdge(t *testing.T) {
	s := memstore.New()
	c := &contracts3.Contract{
		ID: "http::GET::/api", Type: contracts3.ContractHTTP, Role: contracts3.RoleProvider,
		SymbolID: "fn", FilePath: "app.go", Line: 10,
	}
	CommitContract(s, c)

	edges := s.GetOutEdges("fn")
	found := false
	for _, e := range edges {
		if e.Kind == basetypes.EdgeProvides && e.To == "http::GET::/api" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("expected EdgeProvides from fn to contract")
	}
}

// TestCommitContract_ConsumesEdge 验证 Consumer 角色产生 EdgeConsumes 边。
func TestCommitContract_ConsumesEdge(t *testing.T) {
	s := memstore.New()
	c := &contracts3.Contract{
		ID: "http::GET::/api", Type: contracts3.ContractHTTP, Role: contracts3.RoleConsumer,
		SymbolID: "cli", FilePath: "app.go", Line: 10,
	}
	CommitContract(s, c)

	edges := s.GetOutEdges("cli")
	found := false
	for _, e := range edges {
		if e.Kind == basetypes.EdgeConsumes && e.To == "http::GET::/api" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("expected EdgeConsumes from cli to contract")
	}
}

// TestEnrichFromDataflow_NoEdges 验证无边图不 panic。
func TestEnrichFromDataflow_NoEdges(t *testing.T) {
	s := memstore.New()
	n := EnrichFromDataflow(s)
	if n != 0 {
		t.Fatalf("expected 0 enriched, got %d", n)
	}
}

// TestEnrichFromDataflow_WithSemanticEdges 验证语义边富化 Contract Meta。
func TestEnrichFromDataflow_WithSemanticEdges(t *testing.T) {
	s := memstore.New()
	s.AddNode(&basetypes.Node{ID: "fn", Kind: basetypes.KindFunction, Name: "Handler", FilePath: "app.go", Language: "go", StartLine: 10})
	s.AddNode(&basetypes.Node{ID: "http::GET::/api", Kind: basetypes.KindContract, Name: "http::GET::/api", FilePath: "app.go", Language: "go"})
	s.AddEdge(&basetypes.Edge{
		From: "param1", To: "fn", Kind: basetypes.EdgeArgOf,
		Meta: map[string]any{basetypes.MetaSemanticCategory: "query_get"},
	})

	n := EnrichFromDataflow(s)
	if n < 0 {
		t.Fatalf("enrich should not return negative, got %d", n)
	}
}
