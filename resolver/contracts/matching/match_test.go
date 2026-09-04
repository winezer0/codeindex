package matching

import (
	"testing"

	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
)

// TestMatch_ExactPair verifies that providers and consumers with matching metadata are correctly paired.
func TestMatch_ExactPair(t *testing.T) {
	reg := contractmodel.NewRegistry()
	reg.Add(contractmodel.Contract{ID: "http::GET::/api-p", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
		SymbolID: "srv", FilePath: "srv.go", Meta: map[string]any{basetypes.MetaMethod: "GET", basetypes.MetaPath: "/api"}})
	reg.Add(contractmodel.Contract{ID: "http::GET::/api-c", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleConsumer,
		SymbolID: "cli", FilePath: "cli.go", Meta: map[string]any{basetypes.MetaMethod: "GET", basetypes.MetaPath: "/api"}})
	r := Match(reg)
	if len(r.Matched) != 1 {
		t.Fatalf("expected 1 match, got %d", len(r.Matched))
	}
	if r.Matched[0].Provider.SymbolID != "srv" {
		t.Fatalf("expected provider srv, got %s", r.Matched[0].Provider.SymbolID)
	}
	if r.Matched[0].Consumer.SymbolID != "cli" {
		t.Fatalf("expected consumer cli, got %s", r.Matched[0].Consumer.SymbolID)
	}
}

// TestMatch_OrphanProvider verifies that providers without consumers are marked as orphans.
func TestMatch_OrphanProvider(t *testing.T) {
	reg := contractmodel.NewRegistry()
	reg.Add(contractmodel.Contract{ID: "http::GET::/api", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
		SymbolID: "srv", FilePath: "srv.go"})
	r := Match(reg)
	if len(r.Matched) != 0 {
		t.Fatalf("expected 0 matches, got %d", len(r.Matched))
	}
	if len(r.OrphanProviders) != 1 {
		t.Fatalf("expected 1 orphan provider, got %d", len(r.OrphanProviders))
	}
}

// TestMatch_OrphanConsumer verifies that consumers without providers are marked as orphans.
func TestMatch_OrphanConsumer(t *testing.T) {
	reg := contractmodel.NewRegistry()
	reg.Add(contractmodel.Contract{ID: "http::GET::/api", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleConsumer,
		SymbolID: "cli", FilePath: "cli.go"})
	r := Match(reg)
	if len(r.Matched) != 0 {
		t.Fatalf("expected 0 matches, got %d", len(r.Matched))
	}
	if len(r.OrphanConsumers) != 1 {
		t.Fatalf("expected 1 orphan consumer, got %d", len(r.OrphanConsumers))
	}
}

// TestMatch_DifferentPath verifies that HTTP contracts with different method+path do not pair.
func TestMatch_DifferentPath(t *testing.T) {
	reg := contractmodel.NewRegistry()
	reg.Add(contractmodel.Contract{ID: "http::GET::/users", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
		SymbolID: "srv", FilePath: "srv.go", Meta: map[string]any{basetypes.MetaMethod: "GET", basetypes.MetaPath: "/users"}})
	reg.Add(contractmodel.Contract{ID: "http::GET::/posts", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleConsumer,
		SymbolID: "cli", FilePath: "cli.go", Meta: map[string]any{basetypes.MetaMethod: "GET", basetypes.MetaPath: "/posts"}})
	r := Match(reg)
	if len(r.Matched) != 0 {
		t.Fatalf("expected 0 matches for different paths, got %d", len(r.Matched))
	}
	if len(r.OrphanProviders) != 1 {
		t.Fatalf("expected 1 orphan provider, got %d", len(r.OrphanProviders))
	}
	if len(r.OrphanConsumers) != 1 {
		t.Fatalf("expected 1 orphan consumer, got %d", len(r.OrphanConsumers))
	}
}

func TestMatch_DifferentExternalHTTPHosts(t *testing.T) {
	reg := contractmodel.NewRegistry()
	reg.Add(contractmodel.Contract{ID: "http::GET::/users", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
		SymbolID: "srv", FilePath: "srv.go", Meta: map[string]any{basetypes.MetaMethod: "GET", basetypes.MetaPath: "/users"}})
	reg.Add(contractmodel.Contract{ID: "external::GET::api-a.example::/users", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleConsumer,
		SymbolID: "cli-a", FilePath: "a.go", Meta: map[string]any{basetypes.MetaMethod: "GET", basetypes.MetaPath: "/users", basetypes.MetaHTTPHost: "api-a.example"}})
	reg.Add(contractmodel.Contract{ID: "external::GET::api-b.example::/users", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleConsumer,
		SymbolID: "cli-b", FilePath: "b.go", Meta: map[string]any{basetypes.MetaMethod: "GET", basetypes.MetaPath: "/users", basetypes.MetaHTTPHost: "api-b.example"}})
	result := Match(reg)
	if len(result.Matched) != 2 {
		t.Fatalf("expected both external consumers to match the path provider, got %d", len(result.Matched))
	}

	reg = contractmodel.NewRegistry()
	reg.Add(contractmodel.Contract{ID: "external::GET::api-a.example::/users", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
		SymbolID: "srv-a", FilePath: "a.go", Meta: map[string]any{basetypes.MetaMethod: "GET", basetypes.MetaPath: "/users", basetypes.MetaHTTPHost: "api-a.example"}})
	reg.Add(contractmodel.Contract{ID: "external::GET::api-b.example::/users", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleConsumer,
		SymbolID: "cli-b", FilePath: "b.go", Meta: map[string]any{basetypes.MetaMethod: "GET", basetypes.MetaPath: "/users", basetypes.MetaHTTPHost: "api-b.example"}})
	result = Match(reg)
	if len(result.Matched) != 0 {
		t.Fatalf("different external hosts unexpectedly matched: %#v", result.Matched)
	}
}

// TestMatch_MultiplePairs verifies same-group provider/consumer pairing (matched by metadata).
func TestMatch_MultiplePairs(t *testing.T) {
	reg := contractmodel.NewRegistry()
	reg.Add(contractmodel.Contract{ID: "http::GET::/apiProvider", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
		SymbolID: "srv1", FilePath: "srv.go", Meta: map[string]any{basetypes.MetaMethod: "GET", basetypes.MetaPath: "/api"}})
	reg.Add(contractmodel.Contract{ID: "http::GET::/apiConsumer", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleConsumer,
		SymbolID: "cli1", FilePath: "cli.go", Meta: map[string]any{basetypes.MetaMethod: "GET", basetypes.MetaPath: "/api"}})
	reg.Add(contractmodel.Contract{ID: "http::POST::/apiProvider", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
		SymbolID: "srv2", FilePath: "srv.go", Meta: map[string]any{basetypes.MetaMethod: "POST", basetypes.MetaPath: "/api"}})
	reg.Add(contractmodel.Contract{ID: "http::POST::/apiConsumer", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleConsumer,
		SymbolID: "cli2", FilePath: "cli.go", Meta: map[string]any{basetypes.MetaMethod: "POST", basetypes.MetaPath: "/api"}})
	r := Match(reg)
	// cli1(GET/api) matches srv1(GET/api), cli2(POST/api) matches srv2(POST/api)
	if len(r.Matched) != 2 {
		t.Fatalf("expected 2 matches, got %d", len(r.Matched))
	}
	if len(r.OrphanProviders) != 0 {
		t.Fatalf("expected 0 orphan providers, got %d", len(r.OrphanProviders))
	}
	if len(r.OrphanConsumers) != 0 {
		t.Fatalf("expected 0 orphan consumers, got %d", len(r.OrphanConsumers))
	}
}

// TestMatch_PreservesDuplicateContractIDs verifies that multiple instances with the same ContractID do not overwrite each other.
func TestMatch_PreservesDuplicateContractIDs(t *testing.T) {
	reg := contractmodel.NewRegistry()
	meta := map[string]any{basetypes.MetaMethod: "GET", basetypes.MetaPath: "/api"}
	reg.Add(contractmodel.Contract{ID: "http::GET::/api", NodeID: "provider-a", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider, SymbolID: "handler-a", WorkspaceID: "ws", RepoPrefix: "repo-a", Meta: meta})
	reg.Add(contractmodel.Contract{ID: "http::GET::/api", NodeID: "provider-b", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider, SymbolID: "handler-b", WorkspaceID: "ws", RepoPrefix: "repo-b", Meta: meta})
	reg.Add(contractmodel.Contract{ID: "http::GET::/api", NodeID: "consumer-a", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleConsumer, SymbolID: "client-a", WorkspaceID: "ws", RepoPrefix: "repo-c", Meta: meta})
	result := Match(reg)
	if len(result.Matched) != 2 {
		t.Fatalf("matched = %d, want 2", len(result.Matched))
	}
	if len(result.OrphanProviders) != 0 || len(result.OrphanConsumers) != 0 {
		t.Fatalf("unexpected orphans: providers=%d consumers=%d", len(result.OrphanProviders), len(result.OrphanConsumers))
	}
}

// TestMatch_CrossRepo verifies that pairs from different repos but same workspace are marked CrossRepo=true.
func TestMatch_CrossRepo(t *testing.T) {
	reg := contractmodel.NewRegistry()
	reg.Add(contractmodel.Contract{ID: "http::GET::/api-provider", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
		SymbolID: "srv", FilePath: "srv.go", WorkspaceID: "ws", RepoPrefix: "repo-a",
		Meta: map[string]any{basetypes.MetaMethod: "GET", basetypes.MetaPath: "/api"}})
	reg.Add(contractmodel.Contract{ID: "http::GET::/api-consumer", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleConsumer,
		SymbolID: "cli", FilePath: "cli.go", WorkspaceID: "ws", RepoPrefix: "repo-b",
		Meta: map[string]any{basetypes.MetaMethod: "GET", basetypes.MetaPath: "/api"}})
	r := Match(reg)
	if len(r.Matched) != 1 {
		t.Fatalf("expected 1 cross-repo match, got %d", len(r.Matched))
	}
	if !r.Matched[0].CrossRepo {
		t.Fatal("expected CrossRepo=true for different repo prefixes")
	}
}

// TestMatch_CrossRepoAllowsDifferentProjects verifies that microservice repositories can match across ProjectIDs.
func TestMatch_CrossRepoAllowsDifferentProjects(t *testing.T) {
	reg := contractmodel.NewRegistry()
	meta := map[string]any{basetypes.MetaMethod: "GET", basetypes.MetaPath: "/api"}
	reg.Add(contractmodel.Contract{ID: "provider", NodeID: "provider", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider, WorkspaceID: "ws", ProjectID: "backend", RepoPrefix: "repo-a", Meta: meta})
	reg.Add(contractmodel.Contract{ID: "consumer", NodeID: "consumer", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleConsumer, WorkspaceID: "ws", ProjectID: "frontend", RepoPrefix: "repo-b", Meta: meta})
	result := Match(reg)
	if len(result.Matched) != 1 || !result.Matched[0].CrossRepo || !result.Matched[0].CrossProject {
		t.Fatalf("unexpected cross-project result: %+v", result.Matched)
	}
}

// TestMatch_IntraProject verifies that same-project pairs are marked IntraProject=true.
func TestMatch_IntraProject(t *testing.T) {
	reg := contractmodel.NewRegistry()
	reg.Add(contractmodel.Contract{ID: "http::GET::/api", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
		SymbolID: "srv", FilePath: "srv.go", WorkspaceID: "ws", ProjectID: "proj-a"})
	reg.Add(contractmodel.Contract{ID: "http::GET::/api", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleConsumer,
		SymbolID: "cli", FilePath: "cli.go", WorkspaceID: "ws", ProjectID: "proj-a"})
	r := Match(reg)
	if len(r.Matched) != 1 {
		t.Fatalf("expected 1 match, got %d", len(r.Matched))
	}
	if !r.Matched[0].IntraProject {
		t.Fatal("expected IntraProject=true for same project")
	}
}

// TestMatch_EmptyRegistry verifies that an empty registry does not panic.
func TestMatch_EmptyRegistry(t *testing.T) {
	reg := contractmodel.NewRegistry()
	r := Match(reg)
	if len(r.Matched) != 0 {
		t.Fatalf("expected 0 matches for empty registry, got %d", len(r.Matched))
	}
}

// TestMatch_WorkspaceIsolation verifies that contracts from different workspaces do not pair.
func TestMatch_WorkspaceIsolation(t *testing.T) {
	reg := contractmodel.NewRegistry()
	reg.Add(contractmodel.Contract{ID: "http::GET::/api-ws1", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
		SymbolID: "srv1", FilePath: "srv1.go", WorkspaceID: "ws1",
		Meta: map[string]any{basetypes.MetaMethod: "GET", basetypes.MetaPath: "/api"}})
	reg.Add(contractmodel.Contract{ID: "http::GET::/api-ws2", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
		SymbolID: "srv2", FilePath: "srv2.go", WorkspaceID: "ws2",
		Meta: map[string]any{basetypes.MetaMethod: "GET", basetypes.MetaPath: "/api"}})
	reg.Add(contractmodel.Contract{ID: "http::GET::/api-consumer", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleConsumer,
		SymbolID: "cli", FilePath: "cli.go", WorkspaceID: "ws1",
		Meta: map[string]any{basetypes.MetaMethod: "GET", basetypes.MetaPath: "/api"}})
	r := Match(reg)
	// consumer in ws1 matches only srv1 (same workspace), not srv2
	if len(r.Matched) != 1 {
		t.Fatalf("expected 1 match (workspace isolated), got %d", len(r.Matched))
	}
	if r.Matched[0].Provider.SymbolID != "srv1" {
		t.Fatalf("expected provider srv1, got %s", r.Matched[0].Provider.SymbolID)
	}
}

// TestMatch_IgnoresUnknownRole verifies that non-provider/consumer roles are ignored.
func TestMatch_IgnoresUnknownRole(t *testing.T) {
	reg := contractmodel.NewRegistry()
	reg.Add(contractmodel.Contract{ID: "http::GET::/api", Type: contractmodel.ContractHTTP, Role: "unknown",
		SymbolID: "x", FilePath: "x.go"})
	r := Match(reg)
	if len(r.Matched) != 0 {
		t.Fatalf("expected 0 matches for unknown role, got %d", len(r.Matched))
	}
}
func TestMatch_GraphQLFieldMatch(t *testing.T) {
	reg := contractmodel.NewRegistry()
	reg.Add(contractmodel.Contract{ID: "graphql-provider", Type: contractmodel.ContractGraphQL, Role: contractmodel.RoleProvider,
		SymbolID: "resolver", FilePath: "schema.graphql", Meta: map[string]any{basetypes.MetaType: "Query", basetypes.MetaField: "user"}})
	reg.Add(contractmodel.Contract{ID: "graphql-consumer", Type: contractmodel.ContractGraphQL, Role: contractmodel.RoleConsumer,
		SymbolID: "client", FilePath: "client.go", Meta: map[string]any{basetypes.MetaType: "Query", basetypes.MetaField: "user", basetypes.MetaOperation: "GetUser"}})
	r := Match(reg)
	if len(r.Matched) != 1 {
		t.Fatalf("expected 1 GraphQL match, got %d", len(r.Matched))
	}
	if r.Matched[0].Provider.SymbolID != "resolver" {
		t.Fatalf("expected resolver provider, got %s", r.Matched[0].Provider.SymbolID)
	}
}

// TestMatch_NestedMetadata verifies that generic contract matching safely compares slices and nested metadata.
func TestMatch_NestedMetadata(t *testing.T) {
	cases := []struct {
		name         string
		providerMeta map[string]any
		consumerMeta map[string]any
		wantMatches  int
	}{
		{
			name:         "equal nested metadata",
			providerMeta: map[string]any{"params": []string{"id"}, "schema": map[string]any{"type": "object"}},
			consumerMeta: map[string]any{"params": []string{"id"}, "schema": map[string]any{"type": "object"}},
			wantMatches:  1,
		},
		{
			name:         "different nested metadata",
			providerMeta: map[string]any{"params": []string{"id"}},
			consumerMeta: map[string]any{"params": []string{"name"}},
			wantMatches:  0,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reg := contractmodel.NewRegistry()
			reg.Add(contractmodel.Contract{ID: "provider", Type: contractmodel.ContractDI, Role: contractmodel.RoleProvider, Meta: tc.providerMeta})
			reg.Add(contractmodel.Contract{ID: "consumer", Type: contractmodel.ContractDI, Role: contractmodel.RoleConsumer, Meta: tc.consumerMeta})
			result := Match(reg)
			if len(result.Matched) != tc.wantMatches {
				t.Fatalf("matched = %d, want %d", len(result.Matched), tc.wantMatches)
			}
		})
	}
}

func TestMatch_TopicContracts(t *testing.T) {
	tests := []struct {
		name         string
		providerMeta map[string]any
		consumerMeta map[string]any
		providerRepo string
		consumerRepo string
		project      string
		wantMatches  int
	}{
		{
			name:         "transport aliases and wildcard",
			providerMeta: map[string]any{basetypes.MetaTransport: "rabbitmq", basetypes.MetaTopic: "orders.created"},
			consumerMeta: map[string]any{basetypes.MetaTransport: "amqp", basetypes.MetaTopic: "orders.*"},
			providerRepo: "provider", consumerRepo: "consumer", wantMatches: 1,
		},
		{
			name:         "different transports",
			providerMeta: map[string]any{basetypes.MetaTransport: "kafka", basetypes.MetaTopic: "orders"},
			consumerMeta: map[string]any{basetypes.MetaTransport: "nats", basetypes.MetaTopic: "orders"},
			providerRepo: "provider", consumerRepo: "consumer", wantMatches: 0,
		},
		{
			name:         "unknown transport cannot cross repository",
			providerMeta: map[string]any{basetypes.MetaTransport: "unknown", basetypes.MetaTopic: "orders"},
			consumerMeta: map[string]any{basetypes.MetaTransport: "pubsub", basetypes.MetaTopic: "orders"},
			providerRepo: "provider", consumerRepo: "consumer", project: "app", wantMatches: 0,
		},
		{
			name:         "unknown transport matches inside project",
			providerMeta: map[string]any{basetypes.MetaTransport: "unknown", basetypes.MetaTopic: "orders"},
			consumerMeta: map[string]any{basetypes.MetaTransport: "generic", basetypes.MetaTopic: "orders"},
			providerRepo: "repo", consumerRepo: "repo", project: "app", wantMatches: 1,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			registry := contractmodel.NewRegistry()
			registry.Add(contractmodel.Contract{
				ID: "provider", Type: contractmodel.ContractTopic, Role: contractmodel.RoleProvider,
				RepoPrefix: test.providerRepo, WorkspaceID: "workspace", ProjectID: test.project, Meta: test.providerMeta,
			})
			registry.Add(contractmodel.Contract{
				ID: "consumer", Type: contractmodel.ContractTopic, Role: contractmodel.RoleConsumer,
				RepoPrefix: test.consumerRepo, WorkspaceID: "workspace", ProjectID: test.project, Meta: test.consumerMeta,
			})
			if got := len(Match(registry).Matched); got != test.wantMatches {
				t.Fatalf("matched = %d, want %d", got, test.wantMatches)
			}
		})
	}
}
