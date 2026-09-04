package contractmodel

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

func TestMakeHTTPContractID_NormalizesPath(t *testing.T) {
	id, path, params := MakeHTTPContractID("GET", "/users/:id")
	require.Equal(t, "http::GET::/users/{p1}", id)
	require.Equal(t, "/users/{p1}", path)
	require.Equal(t, []string{"id"}, params)
}

func TestMakeHTTPConsumerContractIDPreservesExternalHost(t *testing.T) {
	id, path, host, external, params := MakeHTTPConsumerContractID("get", "https://WWW.Baidu.com:443/users/:id?from=search")
	require.Equal(t, "external::GET::www.baidu.com:443::/users/{p1}", id)
	require.Equal(t, "/users/{p1}", path)
	require.Equal(t, "www.baidu.com:443", host)
	require.True(t, external)
	require.Equal(t, []string{"id"}, params)
}

// TestMakeContractIDSeparatesProtocols verifies that identical service methods do not collide across protocols.
func TestMakeContractIDSeparatesProtocols(t *testing.T) {
	grpcID := MakeContractID(ContractGRPC, "GetUser", "GetUser", "UserService", "")
	thriftID := MakeContractID(ContractThrift, "GetUser", "GetUser", "UserService", "")
	require.NotEqual(t, grpcID, thriftID)
	require.Equal(t, "grpc::UserService::GetUser", grpcID)
	require.Equal(t, "thrift::UserService::GetUser", thriftID)
	require.NotContains(t, grpcID, "NODE::")
	require.NotContains(t, thriftID, "NODE::")
}

func TestMakeContractIDKeepsEnvironmentIdentityReadable(t *testing.T) {
	id := MakeContractID(ContractEnv, "DataSourceName", "", "", "env")
	require.Equal(t, "env::DataSourceName", id)
	require.NotContains(t, id, "NODE::")
}
func TestRegistryIndexesContracts(t *testing.T) {
	reg := NewRegistry()
	c := Contract{
		ID:          "http::GET::/users",
		Type:        ContractHTTP,
		Role:        RoleProvider,
		SymbolID:    "handler",
		FilePath:    "app.go",
		RepoPrefix:  "repo",
		WorkspaceID: "workspace",
	}
	reg.Add(c)
	all := reg.All()
	require.Len(t, all, 1)
	require.Equal(t, c.ID, all[0].ID)
	require.Len(t, reg.ByFile("app.go"), 1)
}
func TestContractNodeIDUsesContractQualName(t *testing.T) {
	contract := Contract{
		ID: "http::GET::/users", Type: ContractHTTP, Role: RoleProvider,
		QualName: "GET /users",
		SymbolID: "NODE::[function]::[handler]::[main.go]::[3]::[0]",
		FilePath: "main.go", Line: 3, Language: basetypes.LanguageGo,
	}
	parsed := basetypes.ToNodeFromID(ContractNodeID(contract))
	require.Equal(t, contract.ID, parsed.Name)
	require.Equal(t, contract.QualName, parsed.QualName)
	require.NotEqual(t, contract.SymbolID, parsed.QualName)
}

func TestContractQualNameFallsBackToContractID(t *testing.T) {
	contract := Contract{ID: "env::DataSourceName", Type: ContractEnv, Role: RoleConsumer}
	require.Equal(t, contract.ID, ContractQualName(contract))
}

func TestContractNodeIDSeparatesInstancesFromContractID(t *testing.T) {
	provider := Contract{ID: "env::DataSourceName", Type: ContractEnv, Role: RoleProvider, FilePath: "conf.go", Line: 10}
	consumer := provider
	consumer.Role = RoleConsumer
	consumer.Line = 20

	providerNode := basetypes.ToNodeFromID(ContractNodeID(provider))
	consumerNode := basetypes.ToNodeFromID(ContractNodeID(consumer))
	require.NotEqual(t, ContractNodeID(provider), ContractNodeID(consumer))
	require.Equal(t, provider.ID, providerNode.Name)
	require.Equal(t, provider.ID, providerNode.QualName)
	require.Equal(t, string(RoleProvider), providerNode.TypeName)
	require.Equal(t, string(RoleConsumer), consumerNode.TypeName)
}
func TestRegistryReplaceByID(t *testing.T) {
	reg := NewRegistry()
	reg.Add(Contract{ID: "a", Type: ContractHTTP, Role: RoleProvider, FilePath: "old.go"})
	reg.ReplaceByID("a", []Contract{{Type: ContractHTTP, Role: RoleConsumer, FilePath: "new.go"}})
	all := reg.All()
	require.Len(t, all, 1)
	require.Equal(t, "a", all[0].ID)
	require.Equal(t, RoleConsumer, all[0].Role)
	require.Empty(t, reg.ByFile("old.go"))
	require.Len(t, reg.ByFile("new.go"), 1)
}
func TestApplyParserContextToContract_FillsFieldsAndMeta(t *testing.T) {
	contract := Contract{
		ID:       "http::GET::/users",
		Type:     ContractHTTP,
		Role:     RoleProvider,
		FilePath: "app.go",
		Meta:     map[string]any{basetypes.MetaModuleName: "custom"},
	}
	context := &basetypes.ParserContext{
		Workspace: &basetypes.WorkspaceContext{
			Root:        "/workspace",
			RepoPrefix:  "repo-a",
			WorkspaceID: "ws-1",
			ProjectID:   "project-a",
		},
		Module: &basetypes.ModuleContext{
			Root:       "/workspace/app",
			Language:   "go",
			ModuleName: "example/app",
		},
	}
	ApplyParserContextToContract(&contract, context)
	require.Equal(t, "repo-a", contract.RepoPrefix)
	require.Equal(t, "ws-1", contract.WorkspaceID)
	require.Equal(t, "project-a", contract.ProjectID)
	require.Empty(t, contract.PkgName)
	require.Equal(t, "custom", contract.Meta[basetypes.MetaModuleName])
	require.Equal(t, "/workspace/app", contract.Meta[basetypes.MetaModuleRoot])
	require.Equal(t, "go", contract.Meta[basetypes.MetaModuleLanguage])
	require.Equal(t, "/workspace", contract.Meta[basetypes.MetaWorkspaceRoot])
}
