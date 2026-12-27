package indexer_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/codeindex/resolver/calltarget"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/lexical"
)

// csharpLexicalGraph validates independent call identities and serializes the complete graph.
func csharpLexicalGraph(t *testing.T, store graph_store.ContextGraphWriter, edited bool) string {
	t.Helper()
	nodes, err := graph_store.ReadAllNodesStrict(t.Context(), store)
	require.NoError(t, err)
	edges, err := graph_store.ReadAllEdgesStrict(t.Context(), store)
	require.NoError(t, err)
	declarations := map[string]string{}
	var wire []string
	files := 0
	for _, node := range nodes {
		if node.Kind == basetypes.KindMethod && node.Name == "Hit" {
			declarations[node.TypeName] = node.ID
		}
		if node.Kind == basetypes.KindFile && node.Language == basetypes.LanguageCSharp {
			index, err := lexical.Decode(node)
			require.NoError(t, err)
			require.NotNil(t, index)
			files++
		}
		data, err := json.Marshal(node)
		require.NoError(t, err)
		wire = append(wire, "node:"+string(data))
	}
	require.Equal(t, 8, files)
	require.Len(t, declarations, 2)
	csharpAssertCaptureOwners(t, nodes, edges, declarations["Service"])
	csharpAssertAliasTargets(t, nodes, edges, declarations["Other"])
	csharpAssertCallFlow(t, edges)
	expected := map[int]string{6: "Service", 9: "Other", 11: "Service"}
	if edited {
		expected[9] = "Service"
	}
	checked, uncertain, delegateCalls := 0, 0, 0
	for _, edge := range edges {
		data, err := json.Marshal(edge)
		require.NoError(t, err)
		wire = append(wire, "edge:"+string(data))
		if edge.Kind == basetypes.EdgeCalls && filepath.Base(edge.SourceFile) == "DelegateShadow.cs" {
			require.True(t, basetypes.IsUnresolvedTarget(edge.To), "delegate parameter must shadow same-name source method")
			delegateCalls++
		}
		if edge.Kind != basetypes.EdgeCalls || basetypes.ToNodeFromID(edge.To).Name != "Hit" {
			continue
		}
		switch filepath.Base(edge.SourceFile) {
		case "Caller.cs":
			require.Contains(t, expected, edge.Line)
			require.Equal(t, declarations[expected[edge.Line]], edge.To, "exact target at line %d", edge.Line)
			require.Equal(t, basetypes.ResolutionResolved, edge.ResolutionState)
			checked++
		case "Uncertain.cs", "Generic.cs":
			require.True(t, basetypes.IsUnresolvedTarget(edge.To))
			require.Zero(t, edge.ResolutionEvidence&basetypes.EvidenceSystemCatalog)
			uncertain++
		}
	}
	require.Equal(t, 3, checked)
	require.Equal(t, 2, uncertain)
	require.Equal(t, 1, delegateCalls)
	sort.Strings(wire)
	return strings.Join(wire, "\n")
}

// csharpAssertCallFlow requires argument and result projections to use the structural callee.
func csharpAssertCallFlow(t *testing.T, edges []*basetypes.Edge) {
	t.Helper()
	calls, parameterOwners := map[string]string{}, map[string]string{}
	for _, edge := range edges {
		if edge.Kind == basetypes.EdgeParamOf {
			parameterOwners[edge.From] = edge.To
		}
		if edge.Kind == basetypes.EdgeCalls && filepath.Base(edge.SourceFile) == "Caller.cs" && basetypes.ToNodeFromID(edge.To).Name == "Hit" {
			calls[fmt.Sprintf("%d:%d", edge.Line, edge.SourceCol)] = edge.To
		}
	}
	arguments, results := 0, 0
	var resultSites []string
	for _, edge := range edges {
		if filepath.Base(edge.SourceFile) != "Caller.cs" {
			continue
		}
		if edge.Kind == basetypes.EdgeReturnsTo {
			resultSites = append(resultSites, fmt.Sprintf("%d:%d %s %v", edge.Line, edge.SourceCol, basetypes.ToNodeFromID(edge.From).Name, edge.Meta))
		}
		callee := calls[fmt.Sprintf("%d:%d", edge.Line, edge.SourceCol)]
		if callee == "" {
			continue
		}
		if edge.Kind == basetypes.EdgeArgOf {
			require.Equal(t, callee, parameterOwners[edge.To])
			arguments++
		}
		if edge.Kind == basetypes.EdgeReturnsTo && edge.Meta[basetypes.MetaReturnsToCall] == true {
			require.Equal(t, callee, edge.From)
			results++
		}
	}
	require.Equal(t, 3, arguments)
	require.Positive(t, results, "result sites: %v", resultSites)
}

// csharpAssertAliasTargets separates canonical type aliases from nearer value declarations.
func csharpAssertAliasTargets(t *testing.T, nodes []*basetypes.Node, edges []*basetypes.Edge, otherHit string) {
	t.Helper()
	makeID := ""
	for _, node := range nodes {
		if node.Kind == basetypes.KindMethod && node.TypeName == "Service" && node.Name == "Make" {
			makeID = node.ID
		}
	}
	require.NotEmpty(t, makeID)
	var sites []int
	for _, edge := range edges {
		if edge.Kind != basetypes.EdgeCalls || filepath.Base(edge.SourceFile) != "Aliases.cs" {
			continue
		}
		want := map[int]string{8: otherHit, 9: makeID}
		require.Contains(t, want, edge.Line)
		require.Equal(t, want[edge.Line], edge.To)
		if edge.Line == 9 {
			require.Equal(t, "Factory", edge.Meta[basetypes.MetaImportLocalName])
		}
		sites = append(sites, edge.Line)
	}
	require.ElementsMatch(t, []int{8, 9}, sites)
}

// csharpAssertCaptureOwners keeps nested calls and captured parameters on their exact owners.
func csharpAssertCaptureOwners(t *testing.T, nodes []*basetypes.Node, edges []*basetypes.Edge, hit string) {
	t.Helper()
	byID := map[string]*basetypes.Node{}
	for _, node := range nodes {
		byID[node.ID] = node
	}
	var owners []string
	var captured []string
	for _, edge := range edges {
		if filepath.Base(edge.SourceFile) != "Captures.cs" {
			continue
		}
		if edge.Kind == basetypes.EdgeCalls && basetypes.ToNodeFromID(edge.To).Name == "Hit" {
			require.Equal(t, hit, edge.To)
			owner := byID[edge.From]
			require.NotNil(t, owner)
			require.Contains(t, []basetypes.NodeKind{basetypes.KindFunction, basetypes.KindClosure}, owner.Kind)
			owners = append(owners, owner.ID)
		}
		if edge.Kind == basetypes.EdgeCaptures {
			parameter := byID[edge.To]
			require.NotNil(t, parameter)
			require.Equal(t, basetypes.KindParam, parameter.Kind)
			require.Equal(t, "client", parameter.Name)
			require.Equal(t, 3, parameter.StartLine)
			captured = append(captured, edge.From)
		}
	}
	require.Len(t, owners, 3)
	require.ElementsMatch(t, owners, captured)
	require.NotEqual(t, owners[0], owners[1])
	require.NotEqual(t, owners[1], owners[2])
	require.NotEqual(t, owners[0], owners[2])
}

// TestCSharpLexicalLifecycle covers both stores without short-mode or environment skips.
func TestCSharpLexicalLifecycle(t *testing.T) {
	fixture, err := testfixture.Path("others/builtin-binding/csharp/lifecycle")
	require.NoError(t, err)
	root := t.TempDir()
	require.NoError(t, os.CopyFS(root, os.DirFS(fixture)))
	path := filepath.Join(root, "Caller.cs")
	original, err := os.ReadFile(path)
	require.NoError(t, err)
	edited := strings.Replace(string(original), "Other slot = new Other()", "Service slot = new Service()", 1)
	require.NotEqual(t, string(original), edited)
	var baseline string
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			store := bindingMatrixStore(t, backend)
			idx := bindingMatrixIndexer(t, store)
			result, err := idx.IndexCtx(t.Context(), root)
			require.NoError(t, err)
			require.Empty(t, result.FailedFiles)
			before := csharpLexicalGraph(t, store, false)
			if baseline == "" {
				baseline = before
			}
			require.Equal(t, baseline, before)
			for _, stage := range []struct {
				source string
				edited bool
			}{{edited, true}, {string(original), false}} {
				require.NoError(t, os.WriteFile(path, []byte(stage.source), 0600))
				result, err = idx.ReindexFilesContext(t.Context(), root, []string{"Caller.cs"})
				require.NoError(t, err)
				require.Empty(t, result.FailedFiles)
				fresh := bindingMatrixStore(t, backend)
				full, err := bindingMatrixIndexer(t, fresh).IndexCtx(t.Context(), root)
				require.NoError(t, err)
				require.Empty(t, full.FailedFiles)
				want := csharpLexicalGraph(t, fresh, stage.edited)
				require.Equal(t, want, csharpLexicalGraph(t, store, stage.edited))
				for range 2 {
					_, err = calltarget.New(store).ResolveAllResult(t.Context())
					require.NoError(t, err)
					require.Equal(t, want, csharpLexicalGraph(t, store, stage.edited))
				}
			}
			require.NoError(t, os.Remove(path))
			_, err = idx.ReindexFilesContext(t.Context(), root, []string{"Caller.cs"})
			require.NoError(t, err)
			edges, err := graph_store.ReadAllEdgesStrict(t.Context(), store)
			require.NoError(t, err)
			for _, edge := range edges {
				require.NotEqual(t, "Caller.cs", filepath.Base(edge.SourceFile))
			}
			require.NoError(t, os.WriteFile(path, original, 0600))
			_, err = idx.ReindexFilesContext(t.Context(), root, []string{"Caller.cs"})
			require.NoError(t, err)
			require.Equal(t, before, csharpLexicalGraph(t, store, false))
		})
	}
	memory := graph_memory.New()
	result, err := bindingMatrixIndexer(t, memory).IndexCtx(t.Context(), root)
	require.NoError(t, err)
	require.Empty(t, result.FailedFiles)
	clone, err := memory.CloneContext(t.Context())
	require.NoError(t, err)
	_, err = calltarget.New(clone).ResolveAllResult(t.Context())
	require.NoError(t, err)
	require.Equal(t, baseline, csharpLexicalGraph(t, clone, false))
	dbPath := filepath.Join(t.TempDir(), "csharp.sqlite")
	db, err := graph_sqlite.Open(dbPath)
	require.NoError(t, err)
	result, err = bindingMatrixIndexer(t, db).IndexCtx(t.Context(), root)
	require.NoError(t, err)
	require.Empty(t, result.FailedFiles)
	require.Equal(t, baseline, csharpLexicalGraph(t, db, false))
	require.NoError(t, db.Close())
	reopened, err := graph_sqlite.Open(dbPath)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, reopened.Close()) })
	_, err = calltarget.New(reopened).ResolveAllResult(t.Context())
	require.NoError(t, err)
	require.Equal(t, baseline, csharpLexicalGraph(t, reopened, false), fmt.Sprintf("reopened %s", dbPath))
}
