package indexer_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/dynamicdispatch"
)

type indexedEvidenceCase struct {
	Language    string                `json:"language"`
	File        string                `json:"file"`
	Ordinary    []string              `json:"ordinary"`
	OpaqueLines []int                 `json:"opaque_lines"`
	Dynamic     []indexedEvidenceSite `json:"dynamic"`
}

type indexedEvidenceSite struct {
	Line      int                            `json:"line"`
	Mechanism basetypes.DynamicCallMechanism `json:"mechanism"`
	Key       string                         `json:"key"`
	KeyKind   basetypes.DynamicKeyKind       `json:"key_kind"`
}

// TestAllExtractorEvidenceSurvivesIndexing checks each registered language's evidence on both backends.
// This deterministic publication/reopen gate intentionally remains enabled in short mode.
func TestAllExtractorEvidenceSurvivesIndexing(t *testing.T) {
	wire, err := os.ReadFile(otherFixturePath("dynamic-call-evidence/matrix.json"))
	require.NoError(t, err)
	var cases []indexedEvidenceCase
	require.NoError(t, json.Unmarshal(wire, &cases))
	for _, fixture := range cases {
		for _, backend := range []string{"memory", "sqlite"} {
			t.Run(fixture.Language+"/"+backend, func(t *testing.T) {
				source, err := os.ReadFile(otherFixturePath("dynamic-call-evidence/reflection/" + fixture.File))
				require.NoError(t, err)
				store, reopen := indexDynamicSourceFixture(t, backend, filepath.Base(fixture.File), string(source))
				checkIndexedEvidence(t, fixture, store)
				checkIndexedEvidence(t, fixture, reopen())
			})
		}
	}
}

// checkIndexedEvidence verifies exact dynamic facts while keeping opaque calls and namespace isolation.
func checkIndexedEvidence(t *testing.T, fixture indexedEvidenceCase, store graph_store.Store) {
	t.Helper()
	actual := []indexedEvidenceSite{}
	ordinary := map[string]bool{}
	opaque := map[int]bool{}
	var namespaces []string
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), store) {
		if fixture.Language == basetypes.LanguageMyBatis && edge.Kind == basetypes.EdgeReferences {
			target := basetypes.ToNodeFromID(edge.To)
			if target.NodeKind == basetypes.KindResource {
				require.Equal(t, "record", target.Name)
				if basetypes.IsResolvedTarget(edge.To) {
					node := graph_testutil.Node(t, t.Context(), store, edge.To)
					require.NotNil(t, node)
					require.Equal(t, "evidence.Mapper", node.PkgName)
					require.Equal(t, "record", edge.Meta[basetypes.MetaMybatisResultMap])
				} else {
					require.Equal(t, "other.Mapper", target.PkgName)
					require.Equal(t, "other.Mapper.record", edge.Meta[basetypes.MetaMybatisResultMap])
				}
				continue
			}
			require.Equal(t, "columns", target.Name)
			if basetypes.IsResolvedTarget(edge.To) {
				node := graph_testutil.Node(t, t.Context(), store, edge.To)
				require.NotNil(t, node)
				require.Equal(t, 4, edge.Line, "foreign namespace must not bind to the local fragment")
				require.Equal(t, node.ID, edge.To)
				namespaces = append(namespaces, node.PkgName)
			} else {
				require.Equal(t, 7, edge.Line)
				namespaces = append(namespaces, target.PkgName)
			}
		}
		if edge.Kind != basetypes.EdgeCalls {
			continue
		}
		if fixture.Language != basetypes.LanguageMyBatis {
			require.Positive(t, edge.Line)
			require.Positive(t, edge.SourceCol)
		}
		fact := dynamicdispatch.FactFromEdge(edge)
		if fact.Mechanism != "" {
			actual = append(actual, indexedEvidenceSite{edge.Line, fact.Mechanism, fact.Key, fact.KeyKind})
		} else {
			ordinary[basetypes.ToNodeFromID(edge.To).SymbolName()] = true
			if basetypes.IsUnresolvedTarget(edge.To) && basetypes.ToNodeFromID(edge.To).Name == "*" {
				opaque[edge.Line] = true
			}
		}
		if fixture.Language == basetypes.LanguageJavaScript || fixture.Language == basetypes.LanguageTypeScript {
			if edge.Line == 12 {
				require.Empty(t, basetypes.ToNodeFromID(edge.To).PkgName)
				require.Empty(t, edge.Meta[basetypes.MetaImportPath])
			}
			if edge.Line == 16 {
				require.Equal(t, "./external", edge.Meta[basetypes.MetaImportPath])
			}
		}
	}
	require.ElementsMatch(t, fixture.Dynamic, actual)
	for _, name := range fixture.Ordinary {
		require.True(t, ordinary[name], "missing ordinary %s call", name)
	}
	for _, line := range fixture.OpaqueLines {
		require.True(t, opaque[line], "missing opaque boundary at line %d", line)
	}
	if fixture.Language == basetypes.LanguageMyBatis {
		require.ElementsMatch(t, []string{"evidence.Mapper", "other.Mapper"}, namespaces)
	}
}
