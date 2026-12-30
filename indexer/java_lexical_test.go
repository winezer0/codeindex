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

// javaLexicalGraph checks complete identities and returns canonical JSON for the dual-store gate.
func javaLexicalGraph(t *testing.T, store graph_store.ContextGraphWriter, edited bool) string {
	t.Helper()
	nodes, err := graph_store.ReadAllNodesStrict(t.Context(), store)
	require.NoError(t, err)
	declarations := map[string]*basetypes.Node{}
	for _, node := range nodes {
		if node.Kind == basetypes.KindMethod {
			declarations[fmt.Sprintf("%s.%s/%d", node.TypeName, node.Name, node.StartLine)] = node
		}
		if node.Kind == basetypes.KindFile && node.Language == basetypes.LanguageJava {
			index, err := lexical.Decode(node)
			require.NoError(t, err)
			require.NotNil(t, index)
		}
	}
	expected := map[string][]string{
		"Caller.java:6":  {"Service.hit/3"},
		"Caller.java:7":  {"Other.hit/3"},
		"Caller.java:8":  {"Service.hit/3"},
		"Caller.java:9":  {"Library.choose/3"},
		"Caller.java:14": {"Caller.pick/11", "Caller.pick/12"},
		"Caller.java:17": {"Service.ready/4", "Service.hit/3"},
		"Caller.java:20": {"Service.hit/3"},
		"Caller.java:22": {"Caller.pick/12", "Caller.consume/23", "Caller.pick/11"},
		"Caller.java:24": {"Caller.pick/11"},
		"Child.java:3":   {"Parent.inherited/3"},
	}
	if edited {
		expected["Caller.java:7"] = []string{"Service.hit/3"}
	}
	edges, err := graph_store.ReadAllEdgesStrict(t.Context(), store)
	require.NoError(t, err)
	javaAssertCallFlowTargets(t, edges)
	actual := map[string][]string{}
	unknown := 0
	var wire []string
	for _, node := range nodes {
		if node.Kind == basetypes.KindFile {
			data, err := json.Marshal(node)
			require.NoError(t, err)
			wire = append(wire, string(data))
		}
	}
	for _, edge := range edges {
		data, err := json.Marshal(edge)
		require.NoError(t, err)
		wire = append(wire, string(data))
		if edge.Kind != basetypes.EdgeCalls {
			continue
		}
		target := basetypes.ToNodeFromID(edge.To)
		site := fmt.Sprintf("%s:%d", filepath.Base(edge.SourceFile), edge.Line)
		if site == "Uncertain.java:5" && target.Name == "hit" {
			require.Equal(t, basetypes.ResolutionAmbiguous, edge.ResolutionState)
			require.False(t, target.IsResolved)
			require.Equal(t, basetypes.LexicalUnknown, edge.Meta[basetypes.MetaLexicalState])
			require.Zero(t, edge.ResolutionEvidence&basetypes.EvidenceSystemCatalog)
			candidates, err := basetypes.DecodeCandidateEvidence(edge.Meta[basetypes.MetaCandidateEvidence])
			require.NoError(t, err)
			var identities []string
			for _, candidate := range candidates {
				identities = append(identities, candidate.CandidateID)
			}
			require.ElementsMatch(t, []string{declarations["Service.hit/3"].ID, declarations["Other.hit/3"].ID}, identities)
			unknown++
			continue
		}
		if _, ok := expected[site]; !ok {
			continue
		}
		if target.Name == "Other" || target.Name == "Service" {
			continue
		}
		identity := fmt.Sprintf("%s.%s/%d", target.TypeName, target.Name, target.StartLine)
		declaration := declarations[identity]
		require.NotNil(t, declaration, "%s target %+v edge %+v", site, target, edge)
		require.Equal(t, declaration.ID, edge.To, "complete target at %s", site)
		require.Equal(t, basetypes.ResolutionResolved, edge.ResolutionState)
		actual[site] = append(actual[site], identity)
	}
	require.Equal(t, 1, unknown)
	for site, want := range expected {
		require.ElementsMatch(t, want, actual[site], site)
	}
	sort.Strings(wire)
	return strings.Join(wire, "\n")
}

// javaAssertCallFlowTargets requires structural, argument and result edges to share exact callees.
func javaAssertCallFlowTargets(t *testing.T, edges []*basetypes.Edge) {
	t.Helper()
	calls := map[int]string{}
	parameterOwners := map[string]string{}
	for _, edge := range edges {
		if edge.Kind == basetypes.EdgeParamOf {
			parameterOwners[edge.From] = edge.To
		}
		if edge.Kind == basetypes.EdgeCalls && filepath.Base(edge.SourceFile) == "Caller.java" && edge.Line == 22 {
			calls[edge.SourceCol] = edge.To
		}
	}
	var checked []string
	for _, edge := range edges {
		if filepath.Base(edge.SourceFile) != "Caller.java" || edge.Line != 22 {
			continue
		}
		switch edge.Kind {
		case basetypes.EdgeArgOf:
			require.Equal(t, calls[edge.SourceCol], parameterOwners[edge.To], "argument owner at column %d", edge.SourceCol)
			checked = append(checked, "arg:"+basetypes.ToNodeFromID(parameterOwners[edge.To]).Name)
		case basetypes.EdgeReturnsTo:
			if edge.Meta[basetypes.MetaReturnsToCall] != true {
				continue
			}
			require.Equal(t, calls[edge.SourceCol], edge.From, "result source at column %d", edge.SourceCol)
			require.Equal(t, basetypes.ToNodeFromID(edge.From).Name, basetypes.ToNodeFromID(edge.Meta[basetypes.MetaCalleeTarget].(string)).Name)
			checked = append(checked, "return:"+basetypes.ToNodeFromID(edge.From).Name)
		}
	}
	require.ElementsMatch(t, []string{"arg:pick", "arg:consume", "return:pick", "return:pick"}, checked)
}

// TestJavaLexicalLifecycle keeps deterministic Memory/SQLite edits and lifecycle checks in short mode.
func TestJavaLexicalLifecycle(t *testing.T) {
	fixture, err := testfixture.Path("others/builtin-binding/java/lifecycle")
	require.NoError(t, err)
	root := t.TempDir()
	require.NoError(t, os.CopyFS(root, os.DirFS(fixture)))
	path := filepath.Join(root, "Caller.java")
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
			before := javaLexicalGraph(t, store, false)
			if baseline == "" {
				baseline = before
			}
			require.Equal(t, baseline, before)
			for _, stage := range []struct {
				source string
				edited bool
			}{{edited, true}, {string(original), false}} {
				require.NoError(t, os.WriteFile(path, []byte(stage.source), 0600))
				result, err = idx.ReindexFilesContext(t.Context(), root, []string{"Caller.java"})
				require.NoError(t, err)
				require.Empty(t, result.FailedFiles)
				fresh := bindingMatrixStore(t, backend)
				full, err := bindingMatrixIndexer(t, fresh).IndexCtx(t.Context(), root)
				require.NoError(t, err)
				require.Empty(t, full.FailedFiles)
				want := javaLexicalGraph(t, fresh, stage.edited)
				require.Equal(t, want, javaLexicalGraph(t, store, stage.edited))
				for range 2 {
					_, err = calltarget.New(store).ResolveAllResult(t.Context())
					require.NoError(t, err)
					require.Equal(t, want, javaLexicalGraph(t, store, stage.edited))
				}
			}
			require.NoError(t, os.Remove(path))
			_, err = idx.ReindexFilesContext(t.Context(), root, []string{"Caller.java"})
			require.NoError(t, err)
			edges, err := graph_store.ReadAllEdgesStrict(t.Context(), store)
			require.NoError(t, err)
			for _, edge := range edges {
				require.NotEqual(t, "Caller.java", filepath.Base(edge.SourceFile))
			}
			require.NoError(t, os.WriteFile(path, original, 0600))
			_, err = idx.ReindexFilesContext(t.Context(), root, []string{"Caller.java"})
			require.NoError(t, err)
			require.Equal(t, before, javaLexicalGraph(t, store, false))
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
	require.Equal(t, baseline, javaLexicalGraph(t, clone, false))
	dbPath := filepath.Join(t.TempDir(), "java.sqlite")
	db, err := graph_sqlite.Open(dbPath)
	require.NoError(t, err)
	result, err = bindingMatrixIndexer(t, db).IndexCtx(t.Context(), root)
	require.NoError(t, err)
	require.Empty(t, result.FailedFiles)
	require.Equal(t, baseline, javaLexicalGraph(t, db, false))
	require.NoError(t, db.Close())
	reopened, err := graph_sqlite.Open(dbPath)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, reopened.Close()) })
	_, err = calltarget.New(reopened).ResolveAllResult(t.Context())
	require.NoError(t, err)
	require.Equal(t, baseline, javaLexicalGraph(t, reopened, false))
}
