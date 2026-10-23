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

// cLexicalGraph checks namespace separation and exact header declarations before comparing complete graphs.
func cLexicalGraph(t *testing.T, store graph_store.ContextGraphWriter, edited bool) [32]byte {
	t.Helper()
	nodes, err := graph_store.ReadAllNodesStrict(t.Context(), store)
	require.NoError(t, err)
	edges, err := graph_store.ReadAllEdgesStrict(t.Context(), store)
	require.NoError(t, err)
	functions := map[string]string{}
	fields := map[string]string{}
	var records []string
	files := 0
	for _, node := range nodes {
		if node.Kind == basetypes.KindFile && node.Language == basetypes.LanguageC {
			index, err := lexical.Decode(node)
			require.NoError(t, err)
			require.NotNil(t, index)
			files++
		}
		if node.Kind == basetypes.KindFunction {
			functions[filepath.Base(node.FilePath)+":"+node.Name] = node.ID
		}
		if node.Kind == basetypes.KindField && filepath.Base(node.FilePath) == "api.h" {
			fields[node.TypeName+":"+node.Name] = node.ID
		}
		records = append(records, "node:"+lexicalGraphRecord(t, node))
	}
	require.Equal(t, 7, files)
	checked := 0
	fieldReads := 0
	for _, edge := range edges {
		records = append(records, "edge:"+lexicalGraphRecord(t, edge))
		if edge.Kind == basetypes.EdgeReads && filepath.Base(edge.SourceFile) == "caller.c" {
			owner := "Alpha"
			if edited || edge.Line == 6 {
				owner = "Beta"
			}
			want := fields[owner+":value"]
			require.NotEmpty(t, want)
			if edge.To != want {
				t.Errorf("field at %s:%d = %s, want %s", edge.SourceFile, edge.Line, edge.To, want)
			}
			fieldReads++
		}
		if edge.Kind != basetypes.EdgeCalls {
			continue
		}
		file := filepath.Base(edge.SourceFile)
		switch {
		case file == "caller.c":
			name := "alpha"
			if edited {
				name = "beta"
			}
			want := functions["api.h:"+name]
			require.NotEmpty(t, want)
			require.Equal(t, want, edge.To, "%s:%d %+v", file, edge.Line, edge.Meta)
			checked++
		case file == "shadow.c" && edge.Line == 3:
			require.Equal(t, functions["shadow.c:choose"], edge.To)
			checked++
		case file == "shadow.c" && edge.Line == 7 || file == "conditional.c" || file == "macro.c":
			require.True(t, basetypes.IsUnresolvedTarget(edge.To), "%s:%d must remain uncertain: %s", file, edge.Line, edge.To)
			checked++
		}
	}
	require.Equal(t, 6, checked)
	require.Equal(t, 2, fieldReads)
	assertLexicalCallFlow(t, edges)
	sort.Strings(records)
	return sha256.Sum256([]byte(strings.Join(records, "\n")))
}

// TestCLexicalLifecycle preserves persisted facts and graph identities across both storage backends.
// This core indexing correctness gate remains enabled in short mode.
func TestCLexicalLifecycle(t *testing.T) {
	assertLexicalLifecycle(t, lexicalLifecycleCase{
		fixture: "../../vulndemo/others/builtin-binding/c/lifecycle", callFile: "caller.c", verify: cLexicalGraph,
		edit: func(source string) string {
			source = strings.Replace(source, "struct Alpha *client", "struct Beta *client", 1)
			return strings.ReplaceAll(source, "alpha(", "beta(")
		},
	})
}
