package codescan

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

// TestHTTPExtractor_GoStdlibMux verifies Go 1.22+ stdlib mux route detection.
func TestHTTPExtractor_GoStdlibMux(t *testing.T) {
	src := `package main
import "net/http"
func main() {
	http.Handle("GET /users", handler)
	http.Handle("POST /api/posts", postHandler)
}`
	store := memstore.New()
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "main.go", Kind: basetypes.KindFile, Name: "main.go", FilePath: "main.go", Language: basetypes.LanguageGo})
	h := &HTTPExtractor{}
	contracts := h.Extract(context.Background(), "main.go", []byte(src), store)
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

// TestHTTPExtractor_GinRoute verifies Gin framework route detection.
func TestHTTPExtractor_GinRoute(t *testing.T) {
	src := `package main
import "github.com/gin-gonic/gin"
func setup(r *gin.Engine) {
	r.GET("/users", listUsers)
	r.POST("/users", createUser)
	r.DELETE("/users/:id", deleteUser)
}`
	store := memstore.New()
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "routes.go", Kind: basetypes.KindFile, Name: "routes.go", FilePath: "routes.go", Language: basetypes.LanguageGo})
	h := &HTTPExtractor{}
	contracts := h.Extract(context.Background(), "routes.go", []byte(src), store)
	if len(contracts) < 3 {
		t.Fatalf("expected at least 3 gin routes, got %d", len(contracts))
	}
}
func TestHTTPExtractor_GinGroupPrefix(t *testing.T) {
	src := `package main
import "github.com/gin-gonic/gin"
func setup(r *gin.Engine) {
  api := r.Group("/api")
  users := api.Group("/users")
  users.GET("/:id", getUser)
}`
	store := memstore.New()
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "routes.go", Kind: basetypes.KindFile, FilePath: "routes.go", Language: basetypes.LanguageGo})
	contracts := (&HTTPExtractor{}).Extract(context.Background(), "routes.go", []byte(src), store)
	if len(contracts) != 1 || contracts[0].ID != "http::GET::/api/users/{p1}" {
		t.Fatalf("contracts = %#v, want one grouped Gin contract", contracts)
	}
}

// TestHTTPExtractor_GorillaMuxRoutes verifies Gorilla mux prefixes and method chains.
func TestHTTPExtractor_GorillaMuxRoutes(t *testing.T) {
	src := `package main
import "github.com/gorilla/mux"
func list() {}
func create() {}
func setup() {
 r := mux.NewRouter()
 api := r.PathPrefix("/api").Subrouter()
 api.HandleFunc("/users", list).Methods("GET")
 api.HandleFunc("/users", create).Methods("POST", "PUT")
}`
	store := memstore.New()
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "routes.go", Kind: basetypes.KindFile, FilePath: "routes.go", Language: basetypes.LanguageGo})
	contracts := (&HTTPExtractor{}).Extract(context.Background(), "routes.go", []byte(src), store)
	want := map[string]bool{"http::GET::/api/users": false, "http::POST::/api/users": false, "http::PUT::/api/users": false}
	for _, contract := range contracts {
		if _, ok := want[contract.ID]; ok {
			want[contract.ID] = true
			if contract.Meta[basetypes.MetaFramework] != basetypes.FrameworkGorillaMux {
				t.Fatalf("framework = %#v, want Gorilla mux", contract.Meta[basetypes.MetaFramework])
			}
		}
	}
	for id, found := range want {
		if !found {
			t.Fatalf("missing Gorilla mux contract %s; got %#v", id, contracts)
		}
	}
}

// TestHTTPExtractor_GorillaMuxWithoutMethodsUsesAny verifies the default method.
func TestHTTPExtractor_GorillaMuxWithoutMethodsUsesAny(t *testing.T) {
	src := `package main
import "github.com/gorilla/mux"
func handler() {}
func setup() { r := mux.NewRouter(); r.HandleFunc("/health", handler) }`
	store := memstore.New()
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "routes.go", Kind: basetypes.KindFile, FilePath: "routes.go", Language: basetypes.LanguageGo})
	contracts := (&HTTPExtractor{}).Extract(context.Background(), "routes.go", []byte(src), store)
	if len(contracts) != 1 || contracts[0].ID != "http::ANY::/health" {
		t.Fatalf("contracts = %#v, want ANY Gorilla mux contract", contracts)
	}
}

// TestHTTPExtractor_GorillaMuxSkipsParserRoute verifies parser/fallback deduplication.
func TestHTTPExtractor_GorillaMuxSkipsParserRoute(t *testing.T) {
	src := `package main
import "github.com/gorilla/mux"
func handler() {}
func setup() { r := mux.NewRouter(); r.HandleFunc("/health", handler).Methods("GET") }`
	store := memstore.New()
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "routes.go", Kind: basetypes.KindFile, FilePath: "routes.go", Language: basetypes.LanguageGo})
	store.AddNodeContext(context.Background(), &basetypes.Node{
		ID: "route", Kind: basetypes.KindEvent, FilePath: "routes.go", StartLine: 4,
		Meta: map[string]any{basetypes.MetaEventKind: basetypes.EventKindRoute, basetypes.MetaFramework: basetypes.FrameworkGorillaMux},
	})
	contracts := (&HTTPExtractor{}).Extract(context.Background(), "routes.go", []byte(src), store)
	if len(contracts) != 0 {
		t.Fatalf("contracts = %#v, want parser route to suppress fallback", contracts)
	}
}
func TestHTTPExtractor_GoHTTPClientGet(t *testing.T) {
	src := `package client
import "net/http"
func fetch() { client := &http.Client{}; _, _ = client.Get("http://provider/api/xxx") }`
	store := memstore.New()
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "client.go", Kind: basetypes.KindFile, FilePath: "client.go", Language: basetypes.LanguageGo})
	contracts := (&HTTPExtractor{}).Extract(context.Background(), "client.go", []byte(src), store)
	if len(contracts) != 1 || contracts[0].ID != "external::GET::provider::/api/xxx" || contracts[0].Role != contractmodel.RoleConsumer {
		t.Fatalf("contracts = %#v, want one Client.Get consumer", contracts)
	}
	if contracts[0].Meta[basetypes.MetaHTTPHost] != "provider" || contracts[0].Meta[basetypes.MetaHTTPExternal] != true {
		t.Fatalf("HTTP target metadata = %#v, want host/provider and external=true", contracts[0].Meta)
	}
}
func TestHTTPExtractor_GoNewRequestDo(t *testing.T) {
	src := `package client
import "net/http"
func fetch() {
  req, _ := http.NewRequest(http.MethodGet, "http://provider/api/xxx", nil)
  client := &http.Client{}
  _, _ = client.Do(req)
}`
	store := memstore.New()
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "client.go", Kind: basetypes.KindFile, FilePath: "client.go", Language: basetypes.LanguageGo})
	contracts := (&HTTPExtractor{}).Extract(context.Background(), "client.go", []byte(src), store)
	if len(contracts) != 1 || contracts[0].ID != "external::GET::provider::/api/xxx" {
		t.Fatalf("contracts = %#v, want one NewRequest consumer", contracts)
	}
}
func TestHTTPExtractor_GoDynamicClientURLIsIgnored(t *testing.T) {
	src := `package client
import "net/http"
func fetch(path string) { _, _ = http.Get("http://provider" + path) }`
	store := memstore.New()
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "client.go", Kind: basetypes.KindFile, FilePath: "client.go", Language: basetypes.LanguageGo})
	contracts := (&HTTPExtractor{}).Extract(context.Background(), "client.go", []byte(src), store)
	if len(contracts) != 0 {
		t.Fatalf("dynamic URL produced contracts = %#v", contracts)
	}
}
func TestHTTPExtractor_GinRouteDoesNotUseRegistrationAsHandler(t *testing.T) {
	src := `package main
import "github.com/gin-gonic/gin"
func setup(r *gin.Engine) {
	r.GET("/users", external.GetUsers)
}`
	store := memstore.New()
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "setup", Kind: basetypes.KindFunction, Name: "setup", FilePath: "routes.go", StartLine: 1, EndLine: 4})
	contracts := (&HTTPExtractor{}).Extract(context.Background(), "routes.go", []byte(src), store)
	if len(contracts) == 0 {
		t.Fatal("expected HTTP contract")
	}
	if contracts[0].SymbolID != "" {
		t.Fatalf("symbol id = %q, want unresolved", contracts[0].SymbolID)
	}
	handlers, ok := contracts[0].Meta[basetypes.MetaRouteHandlers].([]string)
	if !ok || len(handlers) != 1 || handlers[0] != "external.GetUsers" {
		t.Fatalf("route handlers = %#v, want [external.GetUsers]", contracts[0].Meta[basetypes.MetaRouteHandlers])
	}
}
func TestHTTPExtractor_DoesNotGuessGoRouterFramework(t *testing.T) {
	src := `package main
func setup(r Router) { r.Get("/users", listUsers) }`
	store := memstore.New()
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "routes.go", Kind: basetypes.KindFile, FilePath: "routes.go", Language: basetypes.LanguageGo})
	contracts := (&HTTPExtractor{}).Extract(context.Background(), "routes.go", []byte(src), store)
	if len(contracts) != 0 {
		t.Fatalf("unexpected guessed contracts: %#v", contracts)
	}
}
func TestHTTPExtractor_GoFallbackRequiresReceiverProof(t *testing.T) {
	src := `package main
import (
	"github.com/gin-gonic/gin"
	"github.com/labstack/echo/v4"
)
type Custom struct{}
func (Custom) Get(string, func()) {}
func setup(r *gin.Engine, e *echo.Echo) {
	var custom Custom
	custom.Get("/custom", handler)
	r.Get("/users", handler)
	e.GET("/echo", handler)
}`
	store := memstore.New()
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "routes.go", Kind: basetypes.KindFile, FilePath: "routes.go", Language: basetypes.LanguageGo})
	contracts := (&HTTPExtractor{}).Extract(context.Background(), "routes.go", []byte(src), store)
	if len(contracts) != 2 {
		t.Fatalf("got %d contracts, want only proven Gin/Echo routes: %#v", len(contracts), contracts)
	}
	for _, contract := range contracts {
		if contract.Meta[basetypes.MetaPath] == "/custom" {
			t.Fatal("custom receiver was incorrectly classified as a framework route")
		}
		if contract.Meta[basetypes.MetaRouterResolutionState] != basetypes.RouterResolutionCandidate {
			t.Fatalf("resolution state = %#v, want candidate", contract.Meta[basetypes.MetaRouterResolutionState])
		}
	}
}
func TestHTTPExtractor_GoFallbackDoesNotBindRegistrationSymbol(t *testing.T) {
	src := `package main
import "github.com/gin-gonic/gin"
func setup(r *gin.Engine) { r.GET("/users", handler) }`
	store := memstore.New()
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "routes.go", Kind: basetypes.KindFile, FilePath: "routes.go", Language: basetypes.LanguageGo})
	contracts := (&HTTPExtractor{}).Extract(context.Background(), "routes.go", []byte(src), store)
	if len(contracts) != 1 {
		t.Fatalf("got %d contracts, want 1", len(contracts))
	}
	if contracts[0].SymbolID != "" {
		t.Fatalf("symbol id = %q, want unresolved", contracts[0].SymbolID)
	}
}
func TestHTTPExtractor_GoFallbackKeepsEvidenceWithinFunction(t *testing.T) {
	tests := []struct {
		name string
		src  string
	}{
		{
			name: "same receiver name in sibling function",
			src: `package main
import "github.com/gin-gonic/gin"
type CustomRouter struct{}
func setup(r *gin.Engine) {}
func other(r CustomRouter) { r.Get("/wrong", handler) }`,
		},
		{
			name: "lookalike import path",
			src: `package main
import "example.com/gin-gonic/gin"
func setup(r *gin.Engine) { r.GET("/wrong", handler) }`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store := memstore.New()
			store.AddNodeContext(context.Background(), &basetypes.Node{ID: "routes.go", Kind: basetypes.KindFile, FilePath: "routes.go", Language: basetypes.LanguageGo})
			contracts := (&HTTPExtractor{}).Extract(context.Background(), "routes.go", []byte(test.src), store)
			if len(contracts) != 0 {
				t.Fatalf("unexpected fallback contracts: %#v", contracts)
			}
		})
	}
}

// TestHTTPExtractor_NoMatch verifies that non-route code produces no contracts.
func TestHTTPExtractor_NoMatch(t *testing.T) {
	src := `package main
func hello() string { return "world" }`
	store := memstore.New()
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "main.go", Kind: basetypes.KindFile, Name: "main.go", FilePath: "main.go", Language: basetypes.LanguageGo})
	h := &HTTPExtractor{}
	contracts := h.Extract(context.Background(), "main.go", []byte(src), store)
	if len(contracts) != 0 {
		t.Fatalf("expected 0 contracts for non-HTTP code, got %d", len(contracts))
	}
}

// TestHTTPExtractor_ClientAlias verifies HTTP client alias detection for consumer contracts.
func TestHTTPExtractor_ClientAlias(t *testing.T) {
	src := `package main
import "net/http"
func call() {
	http.Get("https://api.example.com/users")
	http.Post("https://api.example.com/users", "application/json", nil)
}`
	store := memstore.New()
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "client.go", Kind: basetypes.KindFile, Name: "client.go", FilePath: "client.go", Language: basetypes.LanguageGo})
	h := &HTTPExtractor{ClientAliases: []string{"http"}}
	contracts := h.Extract(context.Background(), "client.go", []byte(src), store)
	if len(contracts) == 0 {
		t.Fatal("expected consumer contracts from client aliases")
	}
}

// TestHTTPExtractor_ConsumerBindsToSlashPathSymbol verifies Windows path normalization.
func TestHTTPExtractor_ConsumerBindsToSlashPathSymbol(t *testing.T) {
	store := memstore.New()
	store.AddNodeContext(context.Background(), &basetypes.Node{
		ID: "client", Kind: basetypes.KindFunction, Name: "FetchUsers",
		QualName: "client.FetchUsers", FilePath: "client/api.go", StartLine: 1, EndLine: 5,
	})
	contracts := (&HTTPExtractor{}).Extract(context.Background(), "client\\api.go", []byte(`package client
import "net/http"
func FetchUsers() { _, _ = http.Get("http://users/api/users") }
`), store)
	if len(contracts) != 1 {
		t.Fatalf("expected one consumer contract, got %d", len(contracts))
	}
	if contracts[0].SymbolID != "client.FetchUsers" {
		t.Fatalf("consumer symbol = %q, want client.FetchUsers", contracts[0].SymbolID)
	}
}

// TestHTTPExtractor_PathParamNormalization verifies path parameter normalization.
func TestHTTPExtractor_PathParamNormalization(t *testing.T) {
	src := `package routes
import "github.com/gin-gonic/gin"
func register(r *gin.Engine) { r.GET("/users/:id", getUser) }`
	store := memstore.New()
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "routes.go", Kind: basetypes.KindFile, Name: "routes.go", FilePath: "routes.go", Language: basetypes.LanguageGo})
	h := &HTTPExtractor{}
	contracts := h.Extract(context.Background(), "routes.go", []byte(src), store)
	found := false
	for _, c := range contracts {
		if c.Type == contractmodel.ContractHTTP {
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

// TestGRPCExtractor_ProtoFile verifies .proto file service definition extraction.
func TestGRPCExtractor_ProtoFile(t *testing.T) {
	src := `syntax = "proto3";
package users;
service UserService {
	rpc GetUser(GetUserRequest) returns (User);
	rpc ListUsers(ListUsersRequest) returns (stream User);
}`
	store := memstore.New()
	g := &GRPCExtractor{}
	contracts := g.Extract(context.Background(), "user.proto", []byte(src), store)
	if len(contracts) != 2 {
		t.Fatalf("expected 2 gRPC contracts, got %d", len(contracts))
	}
	if contracts[0].Type != contractmodel.ContractGRPC {
		t.Fatalf("expected ContractGRPC, got %s", contracts[0].Type)
	}
}

// TestGRPCExtractor_NoMatch verifies that non-gRPC code produces no contracts.
func TestGRPCExtractor_NoMatch(t *testing.T) {
	src := `package main
func hello() {}`
	store := memstore.New()
	g := &GRPCExtractor{}
	contracts := g.Extract(context.Background(), "main.go", []byte(src), store)
	if len(contracts) != 0 {
		t.Fatalf("expected 0 gRPC contracts, got %d", len(contracts))
	}
}
func TestGRPCExtractor_ConsumerUsesConstructorService(t *testing.T) {
	src := `package main
func call(ctx context.Context, conn *grpc.ClientConn) {
	userClient := pb.NewUserServiceClient(conn)
	userClient.GetUser(ctx, req)
}`
	store := memstore.New()
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "call", Kind: basetypes.KindFunction, Name: "call", FilePath: "client.go", StartLine: 2})
	contracts := (&GRPCExtractor{}).Extract(context.Background(), "client.go", []byte(src), store)
	got := findTestContract(contracts, contractmodel.ContractGRPC, contractmodel.RoleConsumer)
	if got == nil {
		t.Fatal("expected gRPC consumer contract")
	}
	if got.Meta[basetypes.MetaService] != "UserService" {
		t.Fatalf("expected service UserService, got %#v", got.Meta[basetypes.MetaService])
	}
	if got.Meta[basetypes.MetaMethod] != "GetUser" {
		t.Fatalf("expected method GetUser, got %#v", got.Meta[basetypes.MetaMethod])
	}
}

func TestGRPCExtractor_NestCodeFirstProviders(t *testing.T) {
	src := []byte(`import { GrpcMethod, GrpcStreamMethod } from '@nestjs/microservices';
class HeroesController {
  @GrpcMethod('HeroesService', 'FindOne')
  findOne(data: unknown) { return data; }

  @GrpcStreamMethod('HeroesService', 'Watch')
  watch(data: unknown) { return data; }
}`)
	store := memstore.New()
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "heroes.ts", Kind: basetypes.KindFile, FilePath: "heroes.ts", Language: basetypes.LanguageTypeScript})
	contracts := (&GRPCExtractor{}).Extract(context.Background(), "heroes.ts", src, store)
	if len(contracts) != 2 {
		t.Fatalf("expected 2 NestJS gRPC providers, got %#v", contracts)
	}
	want := map[string]bool{"grpc::HeroesService::FindOne": false, "grpc::HeroesService::Watch": false}
	for _, contract := range contracts {
		if _, ok := want[contract.ID]; ok {
			want[contract.ID] = true
			if contract.Meta[basetypes.MetaFramework] != basetypes.FrameworkNestJS || contract.Meta[basetypes.MetaTransport] != "grpc" {
				t.Fatalf("NestJS gRPC metadata = %#v", contract.Meta)
			}
		}
	}
	for id, found := range want {
		if !found {
			t.Fatalf("missing NestJS gRPC provider %s", id)
		}
	}
}

// TestGraphQLExtractor_Schema verifies GraphQL schema definition extraction.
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
	contracts := g.Extract(context.Background(), "schema.graphql", []byte(src), store)
	if len(contracts) < 3 {
		t.Fatalf("expected at least 3 GraphQL contracts, got %d", len(contracts))
	}
}

// TestGraphQLExtractor_QueryOperation verifies GraphQL query operation extraction as consumer.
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
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "resolver.go", Kind: basetypes.KindFunction, Name: "fetchUser", FilePath: "resolver.go", Language: basetypes.LanguageGo, StartLine: 5})
	g := &GraphQLExtractor{}
	contracts := g.Extract(context.Background(), "resolver.go", []byte(src), store)
	found := false
	for _, c := range contracts {
		if c.Role == contractmodel.RoleConsumer && c.Meta[basetypes.MetaField] == "user" && c.Meta[basetypes.MetaType] == "Query" {
			found = true
		}
	}
	if !found {
		t.Fatal("expected at least one consumer contract from GraphQL query")
	}
}

// TestGraphQLExtractor_NoMatch verifies that non-GraphQL code produces no contracts.
func TestGraphQLExtractor_NoMatch(t *testing.T) {
	src := `package main
func hello() {}`
	store := memstore.New()
	g := &GraphQLExtractor{}
	contracts := g.Extract(context.Background(), "main.go", []byte(src), store)
	if len(contracts) != 0 {
		t.Fatalf("expected 0 GraphQL contracts, got %d", len(contracts))
	}
}
func TestThriftExtractor_ConsumerMethodCall(t *testing.T) {
	src := `package main
func call(ctx context.Context) {
	client := thrift.NewUserServiceClient(transport)
	client.GetUser(ctx, req)
}`
	store := memstore.New()
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "call", Kind: basetypes.KindFunction, Name: "call", FilePath: "client.go", StartLine: 2})
	contracts := (&ThriftExtractor{}).Extract(context.Background(), "client.go", []byte(src), store)
	got := findTestContract(contracts, contractmodel.ContractThrift, contractmodel.RoleConsumer)
	if got == nil {
		t.Fatal("expected Thrift consumer contract")
	}
	if got.Meta[basetypes.MetaService] != "UserService" {
		t.Fatalf("expected service UserService, got %#v", got.Meta[basetypes.MetaService])
	}
	if got.Meta[basetypes.MetaMethod] != "GetUser" {
		t.Fatalf("expected method GetUser, got %#v", got.Meta[basetypes.MetaMethod])
	}
}

// TestThriftExtractor_IgnoresGRPCGeneratedClient verifies that generic Client names do not cause cross-protocol false positives.
func TestThriftExtractor_IgnoresGRPCGeneratedClient(t *testing.T) {
	src := `package client
func call(conn Conn) {
    userClient := pb.NewUserServiceClient(conn)
    userClient.GetUser(ctx, req)
}`
	contracts := (&ThriftExtractor{}).Extract(context.Background(), "client.go", []byte(src), memstore.New())
	if got := findTestContract(contracts, contractmodel.ContractThrift, contractmodel.RoleConsumer); got != nil {
		t.Fatalf("unexpected Thrift consumer: %+v", got)
	}
}
func TestHandlerBindExtractor_BindsControllerActionSymbol(t *testing.T) {
	src := `Rails.application.routes.draw do
  get '/users/:id', to: 'users#show'
end`
	store := memstore.New()
	store.AddNodeContext(context.Background(), &basetypes.Node{
		ID: "UsersController.show", Kind: basetypes.KindMethod, Name: "show",
		QualName: "UsersController.show", FilePath: "app/controllers/users_controller.rb",
	})
	contracts := (&HandlerBindExtractor{}).Extract(context.Background(), "config/routes.rb", []byte(src), store)
	got := findTestContract(contracts, contractmodel.ContractHTTP, contractmodel.RoleProvider)
	if got == nil {
		t.Fatal("expected Rails HTTP provider contract")
	}
	if got.SymbolID != "UsersController.show" {
		t.Fatalf("expected controller action symbol, got %s", got.SymbolID)
	}
}
func findTestContract(contracts []contractmodel.Contract, typ contractmodel.ContractType, role contractmodel.Role) *contractmodel.Contract {
	for i := range contracts {
		if contracts[i].Type == typ && contracts[i].Role == role {
			return &contracts[i]
		}
	}
	return nil
}
