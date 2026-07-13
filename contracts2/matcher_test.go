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
	// 无 ProjectID 时 CrossProject=false, IntraProject=false（空项目不视为内聚）
	if result.Matched[0].CrossProject {
		t.Errorf("CrossProject = true, want false (same project)")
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
	if len(result.OrphanProviders) != 1 {
		t.Errorf("orphan providers = %d, want 1", len(result.OrphanProviders))
	}
}

// TestMatch_ProjectIsolation 验证项目隔离。
func TestMatch_ProjectIsolation(t *testing.T) {
	reg := NewRegistry()

	reg.Add(Contract{
		ID: "http-provider-proj1", Type: ContractHTTP, Role: RoleProvider,
		WorkspaceID: "myapp", ProjectID: "project-a",
		Meta: map[string]any{"method": "GET", "path": "/users"},
	})
	reg.Add(Contract{
		ID: "http-consumer-proj2", Type: ContractHTTP, Role: RoleConsumer,
		WorkspaceID: "myapp", ProjectID: "project-b",
		Meta: map[string]any{"method": "GET", "path": "/users"},
	})

	result := Match(reg)

	if len(result.Matched) != 0 {
		t.Errorf("matched = %d, want 0 (different projects)", len(result.Matched))
	}
	if len(result.OrphanProviders) != 1 {
		t.Errorf("orphan providers = %d, want 1", len(result.OrphanProviders))
	}
}

// TestMatch_CrossProjectPairing 验证跨项目配对。
func TestMatch_CrossProjectPairing(t *testing.T) {
	reg := NewRegistry()

	reg.Add(Contract{
		ID: "http-provider-no-proj", Type: ContractHTTP, Role: RoleProvider,
		WorkspaceID: "myapp", Meta: map[string]any{"method": "GET", "path": "/users"},
	})
	reg.Add(Contract{
		ID: "http-consumer-proj", Type: ContractHTTP, Role: RoleConsumer,
		WorkspaceID: "myapp", ProjectID: "project-b",
		Meta: map[string]any{"method": "GET", "path": "/users"},
	})

	result := Match(reg)

	if len(result.Matched) != 1 {
		t.Fatalf("matched = %d, want 1 (no project on one side = match)", len(result.Matched))
	}
	if result.Matched[0].IntraProject {
		t.Errorf("IntraProject = true, want false (one side has no project)")
	}
}

// TestMatch_IntraProject 验证项目内配对。
func TestMatch_IntraProject(t *testing.T) {
	reg := NewRegistry()

	reg.Add(Contract{
		ID: "http-provider-same-proj", Type: ContractHTTP, Role: RoleProvider,
		WorkspaceID: "myapp", ProjectID: "same-project",
		Meta: map[string]any{"method": "GET", "path": "/users"},
	})
	reg.Add(Contract{
		ID: "http-consumer-same-proj", Type: ContractHTTP, Role: RoleConsumer,
		WorkspaceID: "myapp", ProjectID: "same-project",
		Meta: map[string]any{"method": "GET", "path": "/users"},
	})

	result := Match(reg)

	if len(result.Matched) != 1 {
		t.Fatalf("matched = %d, want 1 (same project)", len(result.Matched))
	}
	if !result.Matched[0].IntraProject {
		t.Errorf("IntraProject = false, want true (same project)")
	}
	if result.Matched[0].CrossProject {
		t.Errorf("CrossProject = true, want false")
	}
}

// TestMatch_RPCMatching 验证 RPC 类型匹配。
func TestMatch_RPCMatching(t *testing.T) {
	reg := NewRegistry()

	reg.Add(Contract{
		ID: "grpc-UserService-GetUser", Type: ContractGRPC, Role: RoleProvider,
		WorkspaceID: "myapp", ProjectID: "svc-a",
		Meta: map[string]any{"service": "UserService", "method": "GetUser"},
	})
	reg.Add(Contract{
		ID: "grpc-UserService-GetUser-consumer", Type: ContractGRPC, Role: RoleConsumer,
		WorkspaceID: "myapp", ProjectID: "svc-a",
		Meta: map[string]any{"service": "UserService", "method": "GetUser"},
	})

	result := Match(reg)

	if len(result.Matched) != 1 {
		t.Fatalf("matched = %d, want 1 (same service/method)", len(result.Matched))
	}
}

// TestRegistry_AddAndQuery 验证注册表添加和查询。
func TestRegistry_AddAndQuery(t *testing.T) {
	reg := NewRegistry()

	reg.Add(Contract{ID: "test-1", Type: ContractHTTP, Role: RoleProvider})
	reg.Add(Contract{ID: "test-2", Type: ContractHTTP, Role: RoleConsumer})

	if reg.Count() != 2 {
		t.Fatalf("count = %d, want 2", reg.Count())
	}

	all := reg.All()
	if len(all) != 2 {
		t.Fatalf("All() = %d, want 2", len(all))
	}
}

// TestRegistry_ByTypeAndRole 验证按类型/角色查询。
func TestRegistry_ByTypeAndRole(t *testing.T) {
	reg := NewRegistry()

	reg.Add(Contract{ID: "http-provider-1", Type: ContractHTTP, Role: RoleProvider, RepoPrefix: "myapp"})
	reg.Add(Contract{ID: "http-consumer-1", Type: ContractHTTP, Role: RoleConsumer, RepoPrefix: "myapp"})
	reg.Add(Contract{ID: "grpc-provider-1", Type: ContractGRPC, Role: RoleProvider, RepoPrefix: "myapp"})

	providers := reg.ByTypeAndRole(ContractHTTP, RoleProvider, "myapp")
	if len(providers) != 1 {
		t.Errorf("HTTP providers = %d, want 1", len(providers))
	}

	consumers := reg.ByTypeAndRole(ContractHTTP, RoleConsumer, "myapp")
	if len(consumers) != 1 {
		t.Errorf("HTTP consumers = %d, want 1", len(consumers))
	}
}
