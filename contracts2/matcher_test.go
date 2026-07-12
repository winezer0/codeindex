package contracts2

import (
	"testing"
)

// TestMatch_BasicPairing 验证基本配对功能。
func TestMatch_BasicPairing(t *testing.T) {
	reg := NewRegistry()

	reg.Add(Contract{
		ID: "http-GET-users", Type: ContractHTTP, Role: RoleProvider,
		RepoPrefix: "myapp", Meta: map[string]any{"method": "GET", "path": "/users"},
	})
	reg.Add(Contract{
		ID: "http-GET-users-consumer", Type: ContractHTTP, Role: RoleConsumer,
		RepoPrefix: "myapp", Meta: map[string]any{"method": "GET", "path": "/users"},
	})

	result := Match(reg)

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
	reg := NewRegistry()

	reg.Add(Contract{
		ID: "grpc-GetUser", Type: ContractGRPC, Role: RoleProvider,
		RepoPrefix: "myapp", Meta: map[string]any{"service": "UserService", "method": "GetUser"},
	})
	reg.Add(Contract{
		ID: "thrift-GetUser", Type: ContractThrift, Role: RoleConsumer,
		RepoPrefix: "myapp", Meta: map[string]any{"service": "UserService", "method": "GetUser"},
	})

	result := Match(reg)

	if len(result.Matched) != 1 {
		t.Fatalf("matched = %d, want 1 (gRPC/Thrift cross-type)", len(result.Matched))
	}
}

// TestMatch_OrphanContracts 验证孤立契约检测。
func TestMatch_OrphanContracts(t *testing.T) {
	reg := NewRegistry()

	reg.Add(Contract{
		ID: "orphan-provider", Type: ContractHTTP, Role: RoleProvider,
		RepoPrefix: "myapp", Meta: map[string]any{"method": "GET", "path": "/orphan"},
	})

	result := Match(reg)

	if len(result.OrphanProviders) != 1 {
		t.Errorf("orphan providers = %d, want 1", len(result.OrphanProviders))
	}
}

// TestMatch_WorkspaceIsolation 验证工作空间隔离。
func TestMatch_WorkspaceIsolation(t *testing.T) {
	reg := NewRegistry()

	reg.Add(Contract{
		ID: "http-provider-app1", Type: ContractHTTP, Role: RoleProvider,
		RepoPrefix: "app1", Meta: map[string]any{"method": "GET", "path": "/users"},
	})
	reg.Add(Contract{
		ID: "http-consumer-app2", Type: ContractHTTP, Role: RoleConsumer,
		RepoPrefix: "app2", Meta: map[string]any{"method": "GET", "path": "/users"},
	})

	result := Match(reg)

	if len(result.Matched) != 0 {
		t.Errorf("matched = %d, want 0 (different workspaces)", len(result.Matched))
	}
}
