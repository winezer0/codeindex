package indexer_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/calltarget"
	"github.com/winezer0/parser/basetypes"
)

type lexicalLifecycleCase struct {
	fixture, callFile string
	edit              func(string) string
	verify            func(*testing.T, graph_store.ContextGraphWriter, bool) [32]byte
}

type lexicalFlowCallsite struct {
	caller, file string
	line, column int
}

// assertLexicalCallFlow requires every projection to retain its exact structural callable owner.
func assertLexicalCallFlow(t *testing.T, edges []*basetypes.Edge) {
	t.Helper()
	owners := map[string]string{}
	calls := map[lexicalFlowCallsite]*basetypes.Edge{}
	for _, edge := range edges {
		if edge.Kind == basetypes.EdgeParamOf {
			owners[edge.From] = edge.To
		}
		if edge.Kind == basetypes.EdgeCalls || edge.Kind == basetypes.EdgeInstantiates {
			key := lexicalFlowCallsite{edge.From, edge.SourceFile, edge.Line, edge.SourceCol}
			if previous := calls[key]; previous != nil {
				require.Equal(t, previous.To, edge.To, "one structural callsite cannot select different callees")
			}
			calls[key] = edge
		}
	}
	checked := 0
	for _, flow := range edges {
		caller, _ := flow.Meta[basetypes.MetaCallerCallable].(string)
		if caller == "" || flow.SourceCol <= 0 {
			continue
		}
		if flow.Kind != basetypes.EdgeArgOf && !(flow.Kind == basetypes.EdgeReturnsTo && flow.Meta[basetypes.MetaReturnsToCall] == true) {
			continue
		}
		call := calls[lexicalFlowCallsite{caller, flow.SourceFile, flow.Line, flow.SourceCol}]
		require.NotNil(t, call, "projection has no exact structural call: %s:%d:%d", flow.SourceFile, flow.Line, flow.SourceCol)
		if flow.Kind == basetypes.EdgeArgOf {
			if basetypes.IsUnresolvedTarget(call.To) {
				require.True(t, basetypes.IsUnresolvedTarget(flow.To))
			} else if owner := owners[flow.To]; owner != "" {
				require.Equal(t, call.To, owner)
			} else {
				require.Equal(t, call.To, flow.To, "non-parameter projection must retain its exact callee")
			}
		} else {
			want := call.To
			if basetypes.IsUnresolvedTarget(want) {
				want = caller
			}
			require.Equal(t, want, flow.From)
		}
		checked++
	}
	require.GreaterOrEqual(t, checked, 6)
}

// assertLexicalLifecycle checks full graph parity through edits, deletion, restoration and reopen.
func assertLexicalLifecycle(t *testing.T, spec lexicalLifecycleCase) {
	t.Helper()
	fixture, err := filepath.Abs(spec.fixture)
	require.NoError(t, err)
	root := t.TempDir()
	require.NoError(t, os.CopyFS(root, os.DirFS(fixture)))
	path := filepath.Join(root, spec.callFile)
	original, err := os.ReadFile(path)
	require.NoError(t, err)
	edited := spec.edit(string(original))
	require.NotEqual(t, string(original), edited)
	var baseline [32]byte
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			require.NoError(t, os.WriteFile(path, original, 0600))
			t.Cleanup(func() { require.NoError(t, os.WriteFile(path, original, 0600)) })
			store := bindingMatrixStore(t, backend)
			idx := bindingMatrixIndexer(t, store)
			result, err := idx.IndexCtx(t.Context(), root)
			require.NoError(t, err)
			require.Empty(t, result.FailedFiles, "%+v", result.Errors)
			before := spec.verify(t, store, false)
			if baseline == ([32]byte{}) {
				baseline = before
			}
			require.Equal(t, baseline, before)
			for _, stage := range []struct {
				source string
				edited bool
			}{{edited, true}, {string(original), false}} {
				require.NoError(t, os.WriteFile(path, []byte(stage.source), 0600))
				_, err = idx.ReindexFilesContext(t.Context(), root, []string{spec.callFile})
				require.NoError(t, err)
				fresh := bindingMatrixStore(t, backend)
				_, err = bindingMatrixIndexer(t, fresh).IndexCtx(t.Context(), root)
				require.NoError(t, err)
				want := spec.verify(t, fresh, stage.edited)
				require.Equal(t, want, spec.verify(t, store, stage.edited))
				for range 2 {
					_, err = calltarget.New(store).ResolveAllResult(t.Context())
					require.NoError(t, err)
					require.Equal(t, want, spec.verify(t, store, stage.edited))
				}
			}
			require.NoError(t, os.Remove(path))
			_, err = idx.ReindexFilesContext(t.Context(), root, []string{spec.callFile})
			require.NoError(t, err)
			edges, err := graph_store.ReadAllEdgesStrict(t.Context(), store)
			require.NoError(t, err)
			for _, edge := range edges {
				require.NotEqual(t, spec.callFile, filepath.Base(edge.SourceFile))
			}
			require.NoError(t, os.WriteFile(path, original, 0600))
			_, err = idx.ReindexFilesContext(t.Context(), root, []string{spec.callFile})
			require.NoError(t, err)
			require.Equal(t, before, spec.verify(t, store, false))
		})
	}
	if !t.Failed() {
		assertLexicalReopenedGraph(t, root, baseline, spec.verify)
	}
}

// assertLexicalReopenedGraph verifies immutable clone and persisted reopen with language-specific semantic assertions.
func assertLexicalReopenedGraph(t *testing.T, root string, baseline [32]byte, verify func(*testing.T, graph_store.ContextGraphWriter, bool) [32]byte) {
	t.Helper()
	memory := graph_memory.New()
	_, err := bindingMatrixIndexer(t, memory).IndexCtx(t.Context(), root)
	require.NoError(t, err)
	clone, err := memory.CloneContext(t.Context())
	require.NoError(t, err)
	_, err = calltarget.New(clone).ResolveAllResult(t.Context())
	require.NoError(t, err)
	require.Equal(t, baseline, verify(t, clone, false))
	dbPath := filepath.Join(t.TempDir(), "lexical.sqlite")
	db, err := graph_sqlite.Open(dbPath)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	_, err = bindingMatrixIndexer(t, db).IndexCtx(t.Context(), root)
	require.NoError(t, err)
	require.Equal(t, baseline, verify(t, db, false))
	require.NoError(t, db.Close())
	reopened, err := graph_sqlite.Open(dbPath)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, reopened.Close()) })
	_, err = calltarget.New(reopened).ResolveAllResult(t.Context())
	require.NoError(t, err)
	require.Equal(t, baseline, verify(t, reopened, false))
}

// lexicalGraphRecord canonicalizes nested typed metadata and decoded maps without losing numeric precision.
func lexicalGraphRecord(t *testing.T, value any) string {
	t.Helper()
	wire, err := json.Marshal(value)
	require.NoError(t, err)
	var canonical any
	decoder := json.NewDecoder(bytes.NewReader(wire))
	decoder.UseNumber()
	require.NoError(t, decoder.Decode(&canonical))
	wire, err = json.Marshal(canonical)
	require.NoError(t, err)
	return string(wire)
}
