package codescan

import (
	"testing"

	"github.com/winezer0/codeindex/contracts3"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

// TestHTTPExtractor_GoStdlibMux 验证 Go 1.22+ stdlib mux 路由检测。
func TestHTTPExtractor_GoStdlibMux(t *testing.T) {
	src := `package main
import "net/http"
func main() {
	http.Handle("GET /users", handler)
	http.Handle("POST /api/posts", postHandler)
}`
	store := memstore.New()
	store.AddNode(&basetypes.Node{ID: "main.go", Kind: basetypes.KindFile, Name: "main.go", FilePath: "main.go", Language: "go"})

	h := &HTTPExtractor{}
	contracts := h.Extract("main.go", []byte(src), store)

	if len(contracts) != 2 {
		t.Fatalf("expected 2 HTTP contracts, got %d", len(contracts))
	}
	if contracts[0].ID != "http::GET::/users" {
		t.Fatalf("expected http::GET::/users, got %s", contracts[0].ID)
	}
	if contracts[1].ID != "http::POST::/api/posts" {
		t.Fatalf("expected http::POST::/api/posts, got %s", contracts[1].ID)
	}
}

// TestHTTPExtractor_GinRoute 验证 Gin 框架路由检测。
func TestHTTPExtractor_GinRoute(t *testing.T) {
	src := `package main
import "github.com/gin-gonic/gin"
func setup(r *gin.Engine) {
	r.GET("/users", listUsers)
	r.POST("/users", createUser)
	r.DELETE("/users/:id", deleteUser)
}`
	store := memstore.New()
	store.AddNode(&basetypes.Node{ID: "routes.go", Kind: basetypes.KindFile, Name: "routes.go", FilePath: "routes.go", Language: "go"})

	h := &HTTPExtractor{}
	contracts := h.Extract("routes.go", []byte(src), store)

	if len(contracts) < 3 {
		t.Fatalf("expected at least 3 gin routes, got %d", len(contracts))
	}
}

// TestHTTPExtractor_NoMatch 验证无路由代码不产出契约。
func TestHTTPExtractor_NoMatch(t *testing.T) {
	src := `package main
func hello() string { return "world" }`
	store := memstore.New()
	store.AddNode(&basetypes.Node{ID: "main.go", Kind: basetypes.KindFile, Name: "main.go", FilePath: "main.go", Language: "go"})

	h := &HTTPExtractor{}
	contracts := h.Extract("main.go", []byte(src), store)

	if len(contracts) != 0 {
		t.Fatalf("expected 0 contracts for non-HTTP code, got %d", len(contracts))
	}
}

// TestHTTPExtractor_ClientAlias 验证 HTTP 客户端别名检测 consumer 契约。
func TestHTTPExtractor_ClientAlias(t *testing.T) {
	src := `package main
import "net/http"
func call() {
	http.Get("https://api.example.com/users")
	http.Post("https://api.example.com/users", "application/json", nil)
}`
	store := memstore.New()
	store.AddNode(&basetypes.Node{ID: "client.go", Kind: basetypes.KindFile, Name: "client.go", FilePath: "client.go", Language: "go"})

	h := &HTTPExtractor{ClientAliases: []string{"http"}}
	contracts := h.Extract("client.go", []byte(src), store)

	if len(contracts) == 0 {
		t.Fatal("expected consumer contracts from client aliases")
	}
}

// TestHTTPExtractor_PathParamNormalization 验证路径参数规范化。
func TestHTTPExtractor_PathParamNormalization(t *testing.T) {
	src := `r.GET("/users/:id", getUser)`
	store := memstore.New()
	store.AddNode(&basetypes.Node{ID: "routes.go", Kind: basetypes.KindFile, Name: "routes.go", FilePath: "routes.go", Language: "go"})

	h := &HTTPExtractor{}
	contracts := h.Extract("routes.go", []byte(src), store)

	found := false
	for _, c := range contracts {
		if c.Type == contracts3.ContractHTTP {
			found = true
			params, ok := c.Meta[basetypes.MetaPathParams]
			if !ok || len(params.([]string)) == 0 {
				t.Fatal("expected path_params in meta for :id param")
			}
		}
	}
	if !found {
		t.Fatal("expected at least one HTTP contract")
	}
}

// TestGRPCExtractor_ProtoFile 验证 .proto 文件服务定义提取。
func TestGRPCExtractor_ProtoFile(t *testing.T) {
	src := `syntax = "proto3";
package users;
service UserService {
	rpc GetUser(GetUserRequest) returns (User);
	rpc ListUsers(ListUsersRequest) returns (stream User);
}`
	store := memstore.New()

	g := &GRPCExtractor{}
	contracts := g.Extract("user.proto", []byte(src), store)

	if len(contracts) != 2 {
		t.Fatalf("expected 2 gRPC contracts, got %d", len(contracts))
	}
	if contracts[0].Type != contracts3.ContractGRPC {
		t.Fatalf("expected ContractGRPC, got %s", contracts[0].Type)
	}
}

// TestGRPCExtractor_NoMatch 验证非 gRPC 代码不产出契约。
func TestGRPCExtractor_NoMatch(t *testing.T) {
	src := `package main
func hello() {}`
	store := memstore.New()

	g := &GRPCExtractor{}
	contracts := g.Extract("main.go", []byte(src), store)

	if len(contracts) != 0 {
		t.Fatalf("expected 0 gRPC contracts, got %d", len(contracts))
	}
}

// TestGraphQLExtractor_Schema 验证 GraphQL schema 定义提取。
func TestGraphQLExtractor_Schema(t *testing.T) {
	src := `type Query {
	users: [User]
	user(id: ID!): User
}
type Mutation {
	createUser(input: CreateUserInput!): User
}`
	store := memstore.New()

	g := &GraphQLExtractor{}
	contracts := g.Extract("schema.graphql", []byte(src), store)

	if len(contracts) < 3 {
		t.Fatalf("expected at least 3 GraphQL contracts, got %d", len(contracts))
	}
}

// TestGraphQLExtractor_QueryOperation 验证 GraphQL query 操作提取为 consumer。
func TestGraphQLExtractor_QueryOperation(t *testing.T) {
	src := `package main
const query = ` + "`" + `
	query GetUser($id: ID!) {
		user(id: $id) { name email }
	}
` + "`" + `
func fetchUser() {}
`
	store := memstore.New()
	store.AddNode(&basetypes.Node{ID: "resolver.go", Kind: basetypes.KindFunction, Name: "fetchUser", FilePath: "resolver.go", Language: "go", StartLine: 5})

	g := &GraphQLExtractor{}
	contracts := g.Extract("resolver.go", []byte(src), store)

	found := false
	for _, c := range contracts {
		if c.Role == contracts3.RoleConsumer {
			found = true
		}
	}
	if !found {
		t.Fatal("expected at least one consumer contract from GraphQL query")
	}
}

// TestGraphQLExtractor_NoMatch 验证非 GraphQL 代码不产出契约。
func TestGraphQLExtractor_NoMatch(t *testing.T) {
	src := `package main
func hello() {}`
	store := memstore.New()

	g := &GraphQLExtractor{}
	contracts := g.Extract("main.go", []byte(src), store)

	if len(contracts) != 0 {
		t.Fatalf("expected 0 GraphQL contracts, got %d", len(contracts))
	}
}
