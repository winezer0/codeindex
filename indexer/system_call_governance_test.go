package indexer_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestSystemCallGovernanceNative verifies core native catalog admission without SDK providers.
// These small deterministic fixtures gate call identity and remain enabled in short mode.
func TestSystemCallGovernanceNative(t *testing.T) {
	for _, tc := range []struct{ language, symbol, target, version, platform string }{
		{"go", "inspect", "strings.TrimSpace", "", ""},
		{"go", "encode", "encoding/json.Marshal", "", ""},
		{"go", "cancel", "context.WithCancel", "", ""},
		{"java", "inspect", "java.lang.String.trim", "", ""},
		{"java", "first", "java.util.List.get", "", ""},
		{"java", "lookup", "java.util.Map.get", "", ""},
		{"java", "append", "java.lang.StringBuilder.append", "", ""},
		{"java", "strip", "java.lang.String.strip", "11", ""},
		{"java", "strip", "java.lang.String.strip", "8", ""},
		{"java", "strip", "java.lang.String.strip", "", ""},
		{"java", "index", "java.lang.String.indexOf", "", ""},
		{"python", "inspect", "str.strip", "", ""},
		{"python", "decode", "bytes.decode", "", ""},
		{"python", "prefix", "str.removeprefix", "3.10", ""},
		{"python", "prefix", "str.removeprefix", "3.8", ""},
		{"python", "prefix", "str.removeprefix", "", ""},
		{"python", "exception", "SyntaxError", "", ""},
		{"rust", "inspect", "alloc::vec.Vec.len", "", ""},
		{"rust", "option", "core::option.Option.is_some", "", ""},
		{"c", "inspect", "string.h.strlen", "", ""},
		{"c", "process", "windows.h.GetCurrentProcessId", "", "windows"},
		{"c", "process", "windows.h.GetCurrentProcessId", "", "linux"},
		{"c", "process", "windows.h.GetCurrentProcessId", "", ""},
		{"cpp", "inspect", "string.string.size", "", ""},
		{"csharp", "inspect", "System.string.Trim", "", ""},
		{"javascript", "inspect", "JSON.parse", "", ""},
		{"php", "inspect", "json_decode", "", ""},
	} {
		t.Run(tc.language+"/"+tc.symbol+"/"+tc.version+"/"+tc.platform, func(t *testing.T) {
			root, err := testfixture.Path(filepath.ToSlash(filepath.Join("others", "system-call-governance", tc.language)))
			require.NoError(t, err)
			store := graph_memory.New()
			cfg := indexer.DefaultConfig()
			cfg.CrashIsolation, cfg.EnableSemanticPhase, cfg.EnableGoAnalysis, cfg.EnableStdlibCallableFallback = false, false, false, false
			cfg.MaxWorkers = 1
			cfg.SystemEnvironments = map[string]basetypes.SystemEnvironment{tc.language: {Version: tc.version, Platform: tc.platform}}
			idx, err := indexer.New(store, indexer.NewRegistry(), cfg, nil)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, idx.Close()) })
			indexed, err := idx.IndexCtx(t.Context(), root)
			require.NoError(t, err)
			require.Empty(t, indexed.FailedFiles)
			service, err := queryserv.NewService(store)
			require.NoError(t, err)
			result, err := service.GraphQuery(t.Context(), toolscontract.GraphQueryRequest{QueryType: "find_callees", Symbol: "govern" + strings.ToUpper(tc.symbol[:1]) + tc.symbol[1:], Depth: 1})
			require.NoError(t, err)
			if tc.target == "" {
				require.Empty(t, result.Nodes)
				require.Len(t, result.Boundaries, 1)
				return
			}
			require.Empty(t, result.Boundaries)
			require.Len(t, result.Nodes, 1)
			identity := basetypes.ToNodeFromID(result.Nodes[0].ID)
			actual := result.Nodes[0].QualName
			if actual == "" {
				actual = identity.SymbolName()
				if identity.TypeName != "" {
					actual = identity.TypeName + "." + actual
				}
			}
			require.Equal(t, tc.target, actual)
			require.Empty(t, result.Nodes[0].FilePath)
			if tc.symbol == "strip" || tc.symbol == "prefix" || tc.symbol == "process" {
				require.NotEmpty(t, result.Nodes[0].Meta[basetypes.MetaCallableAvailability])
			}
			require.Len(t, result.Edges, 1)
			require.Contains(t, []string{basetypes.OriginASTResolved, basetypes.OriginASTInferred}, result.Edges[0].Origin)
		})
	}
}
