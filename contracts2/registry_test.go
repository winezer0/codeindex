package registry_test

import (
	"testing"

	"github.com/winezer0/codeindex/contracts2"
)

// TestRegistry_AddAndQuery 验证注册表添加和查询。
func TestRegistry_AddAndQuery(t *testing.T) {
	reg := contracts2.NewRegistry()

	c1 := contracts2.Contract{
		ID:       "test-id-1",
		Type:     contracts2.ContractHTTP,
		Role:     contracts2.RoleProvider,
		FilePath: "main.go",
		Line:     10,
	}
	c2 := contracts2.Contract{
		ID:       "test-id-2",
		Type:     contracts2.ContractHTTP,
		Role:     contracts2.RoleConsumer,
		FilePath: "main.go",
		Line:     20,
	}

	reg.Add(c1)
	reg.Add(c2)

	if reg.Count() != 2 {
		t.Fatalf("count = %d, want 2", reg.Count())
	}

	// 验证可以通过 All 获取
	all := reg.All()
	if len(all) != 2 {
		t.Fatalf("All() = %d, want 2", len(all))
	}
}

// TestRegistry_ByTypeAndRole 验证按类型/角色查询。
func TestRegistry_ByTypeAndRole(t *testing.T) {
	reg := contracts2.NewRegistry()

	reg.Add(contracts2.Contract{
		ID: "http-provider-1", Type: contracts2.ContractHTTP, Role: contracts2.RoleProvider, RepoPrefix: "myapp",
	})
	reg.Add(contracts2.Contract{
		ID: "http-consumer-1", Type: contracts2.ContractHTTP, Role: contracts2.RoleConsumer, RepoPrefix: "myapp",
	})
	reg.Add(contracts2.Contract{
		ID: "grpc-provider-1", Type: contracts2.ContractGRPC, Role: contracts2.RoleProvider, RepoPrefix: "myapp",
	})

	providers := reg.ByTypeAndRole(contracts2.ContractHTTP, contracts2.RoleProvider, "myapp")
	if len(providers) != 1 {
		t.Errorf("HTTP providers = %d, want 1", len(providers))
	}

	consumers := reg.ByTypeAndRole(contracts2.ContractHTTP, contracts2.RoleConsumer, "myapp")
	if len(consumers) != 1 {
		t.Errorf("HTTP consumers = %d, want 1", len(consumers))
	}
}
