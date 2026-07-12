package contracts2_test

import (
	"testing"

	"github.com/winezer0/codeindex/contracts2"
)

// TestMatch_BasicPairing 验证基本配对功能。
func TestMatch_BasicPairing(t *testing.T) {
	reg := contracts2.NewRegistry()

	reg.Add(contracts2.Contract{
		ID: "http-GET-users", Type: contracts2.ContractHTTP, Role: contracts2.RoleProvider,
		RepoPrefix: "myapp", Meta: map[string]any{"method": "GET", "path": "/users"},
	})
	reg.Add(contracts2.Contract{
		ID: "http-GET-users-consumer", Type: contracts2.ContractHTTP, Role: contracts2.RoleConsumer,
		RepoPrefix: "myapp", Meta: map[string]any{"method": "GET", "path": "/users"},
	})

	result := contracts2.Match(reg)

	if len(result.Matched) != 1 {
		t.Fatalf("matched = %d, want 1", len(result.Matched))
	}

	if result.Matched[0].Provider.ID != "http-GET-users" {
		t.Errorf("provider = %v, want http-GET-users", result.Matched[0].Provider.ID)
	}
	if result.Matched[0].Consumer.ID != "http-GET-users-consumer" {
		t.Errorf("consumer = %v, want http-GET-users-consumer", result.Matched[0].Consumer.ID)
	}
}

// TestMatch_RPCCrossType 验证 gRPC 与 Thrift 跨类型配对。
func TestMatch_RPCCrossType(t *testing.T) {
	reg := contracts2.NewRegistry()

	reg.Add(contracts2.Contract{
		ID: "grpc-GetUser", Type: contracts2.ContractGRPC, Role: contracts2.RoleProvider,
		RepoPrefix: "myapp", Meta: map[string]any{"service": "UserService", "method": "GetUser"},
	})
	reg.Add(contracts2.Contract{
		ID: "thrift-GetUser", Type: contracts2.ContractThrift, Role: contracts2.RoleConsumer,
		RepoPrefix: "myapp", Meta: map[string]any{"service": "UserService", "method": "GetUser"},
	})

	result := contracts2.Match(reg)

	if len(result.Matched) != 1 {
		t.Fatalf("matched = %d, want 1 (gRPC/Thrift cross-type)", len(result.Matched))
	}
}

// TestMatch_OrphanContracts 验证孤立契约检测。
func TestMatch_OrphanContracts(t *testing.T) {
	reg := contracts2.NewRegistry()

	reg.Add(contracts2.Contract{
		ID: "orphan-provider", Type: contracts2.ContractHTTP, Role: contracts2.RoleProvider,
		RepoPrefix: "myapp", Meta: map[string]any{"method": "GET", "path": "/orphan"},
	})

	result := contracts2.Match(reg)

	if len(result.OrphanProviders) != 1 {
		t.Errorf("orphan providers = %d, want 1", len(result.OrphanProviders))
	}
	if len(result.OrphanConsumers) != 0 {
		t.Errorf("orphan consumers = %d, want 0", len(result.OrphanConsumers))
	}
}

// TestMatch_WorkspaceIsolation 验证工作空间隔离。
func TestMatch_WorkspaceIsolation(t *testing.T) {
	reg := contracts2.NewRegistry()

	reg.Add(contracts2.Contract{
		ID: "http-provider-app1", Type: contracts2.ContractHTTP, Role: contracts2.RoleProvider,
		RepoPrefix: "app1", Meta: map[string]any{"method": "GET", "path": "/users"},
	})
	reg.Add(contracts2.Contract{
		ID: "http-consumer-app2", Type: contracts2.ContractHTTP, Role: contracts2.RoleConsumer,
		RepoPrefix: "app2", Meta: map[string]any{"method": "GET", "path": "/users"},
	})

	result := contracts2.Match(reg)

	if len(result.Matched) != 0 {
		t.Errorf("matched = %d, want 0 (different workspaces)", len(result.Matched))
	}
	if len(result.OrphanProviders) != 1 {
		t.Errorf("orphan providers = %d, want 1", len(result.OrphanProviders))
	}
}
