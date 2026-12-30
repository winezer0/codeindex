package indexer_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
	"github.com/winezer0/parser/tsmgr"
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
		{"java", "whitespace", "java.lang.Character.isWhitespace", "", ""},
		{"java", "identifier", "java.lang.Character.isJavaIdentifierPart", "", ""},
		{"java", "codepoint", "java.lang.Character.toChars", "1.4", ""},
		{"java", "codepoint", "java.lang.Character.toChars", "8", ""},
		{"java", "codepoint", "java.lang.Character.toChars", "", ""},
		{"java", "substring", "java.lang.String.substring", "", ""},
		{"java", "slice", "java.lang.String.substring", "", ""},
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

// TestSystemStringAndCharacterContentPersistence requires native content evidence on both backends.
// Exact content provenance and SQLite parity remain correctness gates in short mode.
func TestSystemStringAndCharacterContentPersistence(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			root, err := testfixture.Path("others/system-call-governance/java")
			require.NoError(t, err)
			store, reopen := callableParameterStore(t, backend)
			options := pipeline.FullValueFlowOptions()
			cfg := indexer.DefaultConfig()
			cfg.CrashIsolation, cfg.EnableSemanticPhase, cfg.EnableGoAnalysis = false, false, false
			cfg.MaxWorkers, cfg.ParserOptions = 1, options
			cfg.SystemEnvironments = map[string]basetypes.SystemEnvironment{basetypes.LanguageJava: {Version: "8"}}
			registry := tsmgr.NewRegistry()
			registry.RegisterAllWithOptions(options)
			idx, err := indexer.New(store, registry, cfg, nil)
			require.NoError(t, err)
			indexed, err := idx.IndexCtx(t.Context(), root)
			require.NoError(t, err)
			require.Empty(t, indexed.FailedFiles)
			check := func() {
				nodes := graph_testutil.AllNodes(t, t.Context(), store)
				edges := graph_testutil.AllEdges(t, t.Context(), store)
				for name, model := range map[string]string{"governSubstring": "java.string.substring", "governSlice": "java.string.substring", "governCodepoint": "java.character.tochars"} {
					var owner string
					for _, node := range nodes {
						if node.Name == name && basetypes.IsCallableNodeKind(node.Kind) {
							owner = node.ID
						}
					}
					require.NotEmpty(t, owner)
					found := false
					for _, edge := range edges {
						if edge.Kind != basetypes.EdgeValueFlow || edge.Meta[basetypes.MetaCallerCallable] != owner || edge.Meta[basetypes.MetaContentModel] != model {
							continue
						}
						require.Equal(t, "value", basetypes.ToNodeFromID(edge.From).Name)
						require.NotEmpty(t, edge.To)
						require.NotEmpty(t, edge.Meta[basetypes.MetaCallSiteID])
						found = true
					}
					require.True(t, found, "missing native content in %s", name)
				}
			}
			check()
			require.NoError(t, idx.Close())
			store = reopen()
			check()
		})
	}
}
