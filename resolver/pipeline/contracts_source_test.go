package pipeline

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
)

// TestContractSourceBindings checks source-dependent wrapper and prefix resolution across root representations.
func TestContractSourceBindings(t *testing.T) {
	fixture, err := testfixture.Path("others/full-value-flow/contract-source")
	require.NoError(t, err)
	for _, name := range []string{"rooted", "absolute", "unavailable"} {
		t.Run(name, func(t *testing.T) {
			root, providerFile, clientFile := fixture, "provider.py", "client.js"
			if name == "absolute" {
				root = ""
				providerFile, clientFile = filepath.Join(fixture, providerFile), filepath.Join(fixture, clientFile)
			}
			if name == "unavailable" {
				root = filepath.Join(t.TempDir(), "missing")
			}
			graph := graph_memory.New()
			provider := contractSourceNode("provider", providerFile, "/items", contractmodel.RoleProvider)
			provider.StartLine = 2
			consumer := contractSourceNode("consumer", clientFile, "/{path}", contractmodel.RoleConsumer)
			consumer.Meta[basetypes.MetaSymbolID] = "wrapper"
			direct := contractSourceNode("direct", "unavailable.py", "/api/items", contractmodel.RoleConsumer)
			caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Name: "caller", FilePath: clientFile, Language: basetypes.LanguageJavaScript}
			wrapper := &basetypes.Node{ID: "wrapper", Kind: basetypes.KindFunction, Name: "wrapper", FilePath: clientFile}
			require.NoError(t, graph.AddBatchContext(t.Context(), []*basetypes.Node{provider, consumer, direct, caller, wrapper},
				[]*basetypes.Edge{{From: caller.ID, To: wrapper.ID, Kind: basetypes.EdgeCalls, SourceFile: clientFile, Line: 1}}))
			result, err := ResolveContracts(ContractInput{Context: t.Context(), Graph: graph, RootPath: root})
			require.NoError(t, err)
			if name == "unavailable" {
				require.Empty(t, result.Matched, "missing source must not invent a concrete consumer")
				return
			}
			require.Len(t, result.Matched, 1, "source-dependent contracts: %+v", result)
			match := result.Matched[0]
			require.Equal(t, "/api/items", match.Provider.Meta[basetypes.MetaPath])
			require.Equal(t, "/api/items", match.Consumer.Meta[basetypes.MetaPath])
			found := false
			for _, candidate := range result.OrphanConsumers {
				if candidate.SymbolID != caller.ID {
					continue
				}
				found = true
				require.Equal(t, "/api/items", candidate.Meta[basetypes.MetaPath])
				require.Equal(t, basetypes.FrameworkInlinedWrapper, candidate.Meta[basetypes.MetaFramework])
			}
			require.True(t, found, "actual source must retain the wrapper consumer")
		})
	}
}

// contractSourceNode builds an isolated contract whose source must supply its concrete route context.
func contractSourceNode(id, file, path string, role contractmodel.Role) *basetypes.Node {
	return &basetypes.Node{ID: id, Kind: basetypes.KindContract, FilePath: file, StartLine: 1,
		Meta: map[string]any{basetypes.MetaContractID: id, basetypes.MetaContractType: string(contractmodel.ContractHTTP),
			basetypes.MetaRole: string(role), basetypes.MetaContractMeta: map[string]any{
				basetypes.MetaPath: path, basetypes.MetaMethod: "GET"}}}
}
