package contracts2

import (
	"testing"
)

// --- TestMatch_RPCCanonicalJoin ---

// TestMatch_RPCCanonicalJoin 验证跨 IDL RPC canonical join。
// gRPC provider 与 Thrift consumer 在相同 service/method 下通过 canonical 匹配。
func TestMatch_RPCCanonicalJoin(t *testing.T) {
	reg := NewRegistry()

	reg.Add(Contract{
		ID: "grpc-provider", Type: ContractGRPC, Role: RoleProvider,
		WorkspaceID: "myapp", Meta: map[string]any{"service": "UserService", "method": "GetUser"},
	})
	reg.Add(Contract{
		ID: "thrift-consumer", Type: ContractThrift, Role: RoleConsumer,
		WorkspaceID: "myapp", Meta: map[string]any{"service": "UserService", "method": "GetUser"},
	})

	result := Match(reg)

	if len(result.Matched) != 1 {
		t.Fatalf("matched = %d, want 1 (gRPC provider + Thrift consumer)", len(result.Matched))
	}
	if result.Matched[0].Provider.ID != "grpc-provider" {
		t.Errorf("provider = %q, want grpc-provider", result.Matched[0].Provider.ID)
	}
	if result.Matched[0].Consumer.ID != "thrift-consumer" {
		t.Errorf("consumer = %q, want thrift-consumer", result.Matched[0].Consumer.ID)
	}
	if len(result.OrphanProviders) != 0 {
		t.Errorf("orphan providers = %d, want 0", len(result.OrphanProviders))
	}
	if len(result.OrphanConsumers) != 0 {
		t.Errorf("orphan consumers = %d, want 0", len(result.OrphanConsumers))
	}
}

// --- TestMatch_RPCCanonicalJoin_CaseInsensitive ---

// TestMatch_RPCCanonicalJoin_CaseInsensitive 验证 canonical join 的大小写不敏感。
func TestMatch_RPCCanonicalJoin_CaseInsensitive(t *testing.T) {
	reg := NewRegistry()

	reg.Add(Contract{
		ID: "grpc-provider", Type: ContractGRPC, Role: RoleProvider,
		WorkspaceID: "myapp",
		Meta: map[string]any{"service": "UserService", "method": "GetUser"},
	})
	// Thrift consumer with different case
	reg.Add(Contract{
		ID: "thrift-consumer", Type: ContractThrift, Role: RoleConsumer,
		WorkspaceID: "myapp",
		Meta: map[string]any{"service": "userservice", "method": "getuser"},
	})

	result := Match(reg)

	if len(result.Matched) != 1 {
		t.Fatalf("matched = %d, want 1 (case-insensitive canonical join)", len(result.Matched))
	}
	if result.Matched[0].Provider.ID != "grpc-provider" {
		t.Errorf("provider = %q, want grpc-provider", result.Matched[0].Provider.ID)
	}
}

// --- TestMatch_RPCCanonicalJoin_NoFamilyMatch ---

// TestMatch_RPCCanonicalJoin_NoFamilyMatch 验证非 RPC 类型不会被 canonical join 误匹配。
func TestMatch_RPCCanonicalJoin_NoFamilyMatch(t *testing.T) {
	reg := NewRegistry()

	// HTTP contracts with different paths — will not exact-match (different path)
	// and should NOT be picked up by RPC canonical join (wrong type family)
	reg.Add(Contract{
		ID: "http-provider", Type: ContractHTTP, Role: RoleProvider,
		WorkspaceID: "myapp",
		Meta: map[string]any{"path": "/users"},
	})
	reg.Add(Contract{
		ID: "http-consumer", Type: ContractHTTP, Role: RoleConsumer,
		WorkspaceID: "myapp",
		Meta: map[string]any{"path": "/admin"},
	})

	result := Match(reg)

	// HTTP contracts should not match via RPC canonical join (not RPC family)
	if len(result.OrphanProviders) != 1 {
		t.Errorf("orphan providers = %d, want 1 (HTTP should not canonical-join)", len(result.OrphanProviders))
	}
	if len(result.OrphanConsumers) != 1 {
		t.Errorf("orphan consumers = %d, want 1 (HTTP should not canonical-join)", len(result.OrphanConsumers))
	}
}

// --- TestMatch_RPCCanonicalJoin_DifferentWorkspace ---

// TestMatch_RPCCanonicalJoin_DifferentWorkspace 验证 canonical join 遵守工作空间隔离。
func TestMatch_RPCCanonicalJoin_DifferentWorkspace(t *testing.T) {
	reg := NewRegistry()

	reg.Add(Contract{
		ID: "grpc-provider", Type: ContractGRPC, Role: RoleProvider,
		WorkspaceID: "ws-a",
		Meta: map[string]any{"service": "UserService", "method": "GetUser"},
	})
	reg.Add(Contract{
		ID: "thrift-consumer", Type: ContractThrift, Role: RoleConsumer,
		WorkspaceID: "ws-b",
		Meta: map[string]any{"service": "UserService", "method": "GetUser"},
	})

	result := Match(reg)

	if len(result.Matched) != 0 {
		t.Fatalf("matched = %d, want 0 (different workspaces)", len(result.Matched))
	}
	if len(result.OrphanProviders) != 1 {
		t.Errorf("orphan providers = %d, want 1", len(result.OrphanProviders))
	}
	if len(result.OrphanConsumers) != 1 {
		t.Errorf("orphan consumers = %d, want 1", len(result.OrphanConsumers))
	}
}

// --- TestMatch_RPCCanonicalJoin_AlreadyMatched ---

// TestMatch_RPCCanonicalJoin_AlreadyMatched 验证已通过精确匹配配对的不会再被 canonical join 重复匹配，
// 且 canonical join 仅配对未匹配的孤儿契约。
func TestMatch_RPCCanonicalJoin_AlreadyMatched(t *testing.T) {
	reg := NewRegistry()

	// Exact match: same service/method exact case → rpcMatch succeeds
	reg.Add(Contract{
		ID: "grpc-provider-exact", Type: ContractGRPC, Role: RoleProvider,
		WorkspaceID: "myapp",
		Meta: map[string]any{"service": "UserService", "method": "GetUser"},
	})
	reg.Add(Contract{
		ID: "thrift-consumer-exact", Type: ContractThrift, Role: RoleConsumer,
		WorkspaceID: "myapp",
		Meta: map[string]any{"service": "UserService", "method": "GetUser"},
	})

	// Orphan RPC contracts that only match via canonical join (different case)
	reg.Add(Contract{
		ID: "grpc-provider-case", Type: ContractGRPC, Role: RoleProvider,
		WorkspaceID: "myapp",
		Meta: map[string]any{"service": "OrderService", "method": "CreateOrder"},
	})
	reg.Add(Contract{
		ID: "thrift-consumer-case", Type: ContractThrift, Role: RoleConsumer,
		WorkspaceID: "myapp",
		Meta: map[string]any{"service": "orderservice", "method": "createorder"},
	})

	result := Match(reg)

	// Expect 2 matches: one exact + one canonical
	if len(result.Matched) != 2 {
		t.Fatalf("matched = %d, want 2", len(result.Matched))
	}

	// Verify both consumers are matched
	consumerIDs := map[string]bool{}
	for _, link := range result.Matched {
		consumerIDs[link.Consumer.ID] = true
	}
	if !consumerIDs["thrift-consumer-exact"] {
		t.Error("thrift-consumer-exact should be matched (exact)")
	}
	if !consumerIDs["thrift-consumer-case"] {
		t.Error("thrift-consumer-case should be matched via canonical join")
	}

	// No remaining orphans
	if len(result.OrphanProviders) != 0 {
		t.Errorf("orphan providers = %d, want 0", len(result.OrphanProviders))
	}
	if len(result.OrphanConsumers) != 0 {
		t.Errorf("orphan consumers = %d, want 0", len(result.OrphanConsumers))
	}
}
