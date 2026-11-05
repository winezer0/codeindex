package indexer_test

import (
	"crypto/sha256"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/lexical"
)

// cppLexicalGraph verifies source identities before comparing every persisted node and edge.
func cppLexicalGraph(t *testing.T, store graph_store.ContextGraphWriter, edited bool) [32]byte {
	t.Helper()
	nodes, err := graph_store.ReadAllNodesStrict(t.Context(), store)
	require.NoError(t, err)
	edges, err := graph_store.ReadAllEdgesStrict(t.Context(), store)
	require.NoError(t, err)
	methods, functions := map[string]string{}, map[int]string{}
	fields := map[string]string{}
	closure := ""
	files := 0
	var records []string
	for _, node := range nodes {
		if node.Kind == basetypes.KindFile && node.Language == basetypes.LanguageCpp {
			index, err := lexical.Decode(node)
			require.NoError(t, err)
			require.NotNil(t, index)
			files++
		}
		if node.Kind == basetypes.KindMethod && node.Name == "hit" && filepath.Base(node.FilePath) == "types.hpp" {
			methods[node.TypeName] = node.ID
		}
		if node.Kind == basetypes.KindField && node.Name == "value" && filepath.Base(node.FilePath) == "types.hpp" {
			fields[node.TypeName] = node.ID
		}
		if (node.Kind == basetypes.KindFunction || node.Kind == basetypes.KindMethod) && filepath.Base(node.FilePath) == "namespaces.cpp" {
			functions[node.StartLine] = node.ID
		}
		if node.Kind == basetypes.KindClosure && filepath.Base(node.FilePath) == "captures.cpp" {
			require.Empty(t, closure)
			closure = node.ID
		}
		records = append(records, "node:"+lexicalGraphRecord(t, node))
	}
	require.Equal(t, 7, files)
	require.Len(t, methods, 2)
	require.Len(t, fields, 2)
	require.NotEmpty(t, closure)
	checked, checkedFields := 0, 0
	sites := map[string][]int{}
	for _, edge := range edges {
		records = append(records, "edge:"+lexicalGraphRecord(t, edge))
		if edge.Kind == basetypes.EdgeReads && filepath.Base(edge.SourceFile) == "caller.cpp" && basetypes.ToNodeFromID(edge.To).NodeKind == basetypes.KindField {
			owner := "Alpha"
			if edited || edge.Line == 6 {
				owner = "Beta"
			}
			require.Equal(t, fields[owner], edge.To)
			checkedFields++
		}
		if edge.Kind != basetypes.EdgeCalls {
			continue
		}
		file := filepath.Base(edge.SourceFile)
		sites[file] = append(sites[file], edge.Line)
		var want string
		uncertain := false
		switch file {
		case "caller.cpp":
			owner := "Alpha"
			if edited || edge.Line == 6 {
				owner = "Beta"
			}
			want = methods[owner]
		case "alpha.cpp":
			want = methods["Alpha"]
		case "beta.cpp":
			want = methods["Beta"]
		case "captures.cpp":
			want = methods["Alpha"]
			if edge.Line == 4 {
				want = closure
			}
		case "namespaces.cpp":
			switch edge.Line {
			case 4, 5:
				want = functions[1]
			case 6:
				want = functions[2]
			case 11:
				want = functions[9]
				if count := edge.ArgCount; count != nil && count.Min == 2 {
					want = functions[10]
				}
			case 8:
				uncertain = true
				require.True(t, basetypes.IsUnresolvedTarget(edge.To))
			default:
				t.Fatalf("unexpected namespace call at line %d", edge.Line)
			}
		case "boundaries.cpp":
			uncertain = true
			require.True(t, basetypes.IsUnresolvedTarget(edge.To), "dependent/indirect call must remain uncertain: %s:%d %s meta=%v", file, edge.Line, edge.To, edge.Meta)
		default:
			t.Fatalf("unexpected call in %s:%d", file, edge.Line)
		}
		if !uncertain {
			require.NotEmpty(t, want, "missing source declaration for %s:%d", file, edge.Line)
			require.Equal(t, want, edge.To, "%s:%d %+v", file, edge.Line, edge.Meta)
		}
		checked++
	}
	for _, lines := range sites {
		sort.Ints(lines)
	}
	require.Equal(t, map[string][]int{
		"alpha.cpp": {2}, "beta.cpp": {2}, "caller.cpp": {3, 6, 8}, "captures.cpp": {3, 4},
		"namespaces.cpp": {4, 5, 6, 8, 11, 11}, "boundaries.cpp": {1, 2, 4, 6, 8, 12, 14},
	}, sites)
	require.Equal(t, 20, checked)
	require.Equal(t, 2, checkedFields)
	assertLexicalCallFlow(t, edges)
	sort.Strings(records)
	return sha256.Sum256([]byte(strings.Join(records, "\n")))
}

// TestCppLexicalLifecycle keeps the core indexing correctness gate active in short mode.
func TestCppLexicalLifecycle(t *testing.T) {
	assertLexicalLifecycle(t, lexicalLifecycleCase{
		fixture: "../../vulndemo/others/builtin-binding/cpp/lifecycle", callFile: "caller.cpp", verify: cppLexicalGraph,
		edit: func(source string) string { return strings.Replace(source, "Alpha &client", "Beta &client", 1) },
	})
}
