package graph_sqlite

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// TestNodeDiagnosticSetsPreserveMeta compares every value with the original metadata codec.
func TestNodeDiagnosticSetsPreserveMeta(t *testing.T) {
	for _, test := range []struct {
		name string
		meta map[string]any
	}{
		{"nil", nil},
		{"empty", map[string]any{}},
		{"absent", map[string]any{"unrelated": "retained"}},
		{"null", map[string]any{basetypes.MetaValueFlowDiagnostics: nil}},
		{"typed null", map[string]any{basetypes.MetaValueFlowDiagnostics: []basetypes.StageDiagnostic(nil)}},
		{"empty typed", map[string]any{basetypes.MetaValueFlowDiagnostics: []basetypes.StageDiagnostic{}}},
		{"empty generic", map[string]any{basetypes.MetaValueFlowDiagnostics: []any{}}},
		{"ordered duplicate count", map[string]any{basetypes.MetaValueFlowDiagnostics: diagnosticSetFixture("first")}},
		{"valid wrong shape", map[string]any{basetypes.MetaValueFlowDiagnostics: map[string]any{"code": "unknown", "count": 9}}},
		{"scalar", map[string]any{basetypes.MetaValueFlowDiagnostics: "unknown"}},
		{"typed nested", map[string]any{
			basetypes.MetaValueFlowDiagnostics: diagnosticSetFixture("nested"),
			basetypes.MetaSignature:            "Run(a)", basetypes.MetaVisibility: "public", basetypes.MetaDoc: "documentation",
			basetypes.MetaComplexity: 3, basetypes.MetaValueFlowGaps: []string{basetypes.GapOpaqueValueFlow},
			"nested": map[string]any{"number": 7, "items": []any{true, nil, "text", map[string]any{"value": 5}}},
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			s := diagnosticTestStore(t)
			want := diagnosticMetaOracle(t, test.meta)
			node := &basetypes.Node{ID: "node", Kind: basetypes.KindFunction, Meta: test.meta}
			require.NoError(t, s.AddNodeContext(t.Context(), node))
			got, err := s.GetNodeContext(t.Context(), node.ID)
			require.NoError(t, err)
			require.Equal(t, want, got.Meta)
			require.Equal(t, want, diagnosticMetaOracle(t, test.meta), "write mutated caller metadata")
			var raw []byte
			require.NoError(t, s.db.QueryRow(`SELECT meta FROM nodes WHERE id = ?`, node.ID).Scan(&raw))
			stored, err := decodeMeta(raw)
			require.NoError(t, err)
			require.NotContains(t, stored, basetypes.MetaValueFlowDiagnostics)
		})
	}
}

// TestNodeDiagnosticSetsShareWithinScope keeps identical complete arrays isolated by scope.
func TestNodeDiagnosticSetsShareWithinScope(t *testing.T) {
	s := diagnosticTestStore(t)
	a, b := testEvictScope("a"), testEvictScope("b")
	first := diagnosticScopedNode(a, "first", "main.go")
	second := diagnosticScopedNode(a, "second", "main.go")
	other := diagnosticScopedNode(b, "other", "main.go")
	for _, node := range []*basetypes.Node{first, second, other} {
		node.Meta = map[string]any{basetypes.MetaValueFlowDiagnostics: diagnosticSetFixture("shared")}
	}
	require.NoError(t, s.AddBatchContext(t.Context(), []*basetypes.Node{first, second, other}, nil))
	diagnosticRequireSetCount(t, s, 2)
	var firstDigest, secondDigest, otherDigest []byte
	require.NoError(t, s.db.QueryRow(`SELECT diagnostic_digest FROM nodes WHERE id = ?`, first.ID).Scan(&firstDigest))
	require.NoError(t, s.db.QueryRow(`SELECT diagnostic_digest FROM nodes WHERE id = ?`, second.ID).Scan(&secondDigest))
	require.NoError(t, s.db.QueryRow(`SELECT diagnostic_digest FROM nodes WHERE id = ?`, other.ID).Scan(&otherDigest))
	require.Len(t, firstDigest, 32)
	require.Equal(t, firstDigest, secondDigest)
	require.Equal(t, firstDigest, otherDigest)
	for _, codeScope := range []scope.CodeScope{a, b} {
		var payload []byte
		require.NoError(t, s.db.QueryRow(`SELECT payload FROM node_diagnostic_sets WHERE scope_id = ? AND digest = ?`, codeScope.ScopeID, firstDigest).Scan(&payload))
		require.NotEmpty(t, payload)
	}
}

// TestNodeDiagnosticSetsRetainCompleteArrayIdentity distinguishes order, counts and duplicates.
func TestNodeDiagnosticSetsRetainCompleteArrayIdentity(t *testing.T) {
	s := diagnosticTestStore(t)
	base := diagnosticSetFixture("same")
	changedCount := append([]basetypes.StageDiagnostic(nil), base...)
	changedCount[0].Count++
	for index, diagnostics := range [][]basetypes.StageDiagnostic{
		base,
		changedCount,
		{base[1], base[0], base[2]},
		{base[0], base[1]},
	} {
		node := &basetypes.Node{ID: []string{"base", "count", "order", "duplicate"}[index], Meta: map[string]any{basetypes.MetaValueFlowDiagnostics: diagnostics}}
		require.NoError(t, s.AddNodeContext(t.Context(), node))
		got, err := s.GetNodeContext(t.Context(), node.ID)
		require.NoError(t, err)
		require.Equal(t, diagnosticMetaOracle(t, node.Meta), got.Meta)
	}
	diagnosticRequireSetCount(t, s, 4)
}

// TestNodeDiagnosticSetsReplacementUpdatesAllColumns verifies cleanup and FTS before reopening.
func TestNodeDiagnosticSetsReplacementUpdatesAllColumns(t *testing.T) {
	for _, test := range []struct {
		name string
		meta map[string]any
		sets int
	}{
		{"same set", map[string]any{basetypes.MetaValueFlowDiagnostics: diagnosticSetFixture("old")}, 1},
		{"new set", map[string]any{basetypes.MetaValueFlowDiagnostics: diagnosticSetFixture("new")}, 1},
		{"clear set", nil, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			s := diagnosticTestStore(t)
			arity := basetypes.ExactArity(2)
			original := &basetypes.Node{ID: "node", Kind: basetypes.KindFunction, Name: "Previousword", QualName: "OldQualified", FilePath: "old.go", ArgCount: &arity,
				Meta: map[string]any{basetypes.MetaValueFlowDiagnostics: diagnosticSetFixture("old"), basetypes.MetaSignature: "Old()", basetypes.MetaVisibility: "public", basetypes.MetaDoc: "Olddocumentation"}}
			require.NoError(t, s.AddNodeContext(t.Context(), original))
			replacement := &basetypes.Node{ID: original.ID, Kind: basetypes.KindFunction, Name: "Replacementword", FilePath: "new.go", Meta: test.meta}
			require.NoError(t, s.AddNodeContext(t.Context(), replacement))
			got, err := s.GetNodeContext(t.Context(), original.ID)
			require.NoError(t, err)
			want := *replacement
			want.Meta = diagnosticMetaOracle(t, test.meta)
			require.Equal(t, &want, got)
			require.Nil(t, got.ArgCount)
			require.Equal(t, "", got.QualName)
			diagnosticRequireSetCount(t, s, test.sets)
			for _, query := range []string{"Previousword", "OldQualified", "Olddocumentation"} {
				hits, err := s.SearchSymbolsContext(t.Context(), graph_store.SymbolQuery{Query: query, Limit: 10})
				require.NoError(t, err)
				require.Empty(t, hits, "stale FTS term %q", query)
			}
			hits, err := s.SearchSymbolsContext(t.Context(), graph_store.SymbolQuery{Query: replacement.Name, Limit: 10})
			require.NoError(t, err)
			require.Len(t, hits, 1)
			require.Equal(t, replacement.ID, hits[0].NodeID)
			var name, qualified, file, doc string
			require.NoError(t, s.db.QueryRow(`SELECT name, qual_name, file_path, doc FROM node_search_fts WHERE node_id = ?`, original.ID).Scan(&name, &qualified, &file, &doc))
			require.Equal(t, []string{replacement.Name, "", "new.go", ""}, []string{name, qualified, file, doc})
			var count int
			require.NoError(t, s.db.QueryRow(`SELECT COUNT(*) FROM node_search_fts WHERE node_id = ?`, original.ID).Scan(&count))
			require.Equal(t, 1, count)
		})
	}
}

// TestNodeDiagnosticSetsReinsertAfterReplacement protects batch caches from trigger cleanup.
func TestNodeDiagnosticSetsReinsertAfterReplacement(t *testing.T) {
	for _, test := range []struct {
		name string
		ids  []string
		sets []string
	}{
		{"interleaved", []string{"a", "b", "a", "c"}, []string{"x", "y", "z", "x"}},
		{"return to previous", []string{"a", "a", "a"}, []string{"x", "y", "x"}},
		{"clear then reuse", []string{"a", "a", "b"}, []string{"x", "", "x"}},
	} {
		for _, shadow := range []bool{false, true} {
			t.Run(test.name+map[bool]string{false: "/direct", true: "/shadow"}[shadow], func(t *testing.T) {
				s := diagnosticTestStore(t)
				var nodes []*basetypes.Node
				want := map[string]map[string]any{}
				for index, id := range test.ids {
					node := &basetypes.Node{ID: id, Kind: basetypes.KindFunction}
					if test.sets[index] != "" {
						node.Meta = map[string]any{basetypes.MetaValueFlowDiagnostics: diagnosticSetFixture(test.sets[index])}
					}
					nodes = append(nodes, node)
					want[id] = diagnosticMetaOracle(t, node.Meta)
				}
				if shadow {
					require.NoError(t, s.BeginShadowLoadContext(t.Context()))
					require.NoError(t, s.AddShadowBatchContext(t.Context(), nodes, nil))
					require.NoError(t, s.FinishShadowLoadContext(t.Context()))
				} else {
					require.NoError(t, s.AddBatchContext(t.Context(), nodes, nil))
				}
				for id, meta := range want {
					got, err := s.GetNodeContext(t.Context(), id)
					require.NoError(t, err)
					require.Equal(t, meta, got.Meta)
				}
				var orphaned int
				require.NoError(t, s.db.QueryRow(`SELECT COUNT(*) FROM node_diagnostic_sets d WHERE NOT EXISTS (SELECT 1 FROM nodes n WHERE n.scope_id = d.scope_id AND n.diagnostic_digest = d.digest)`).Scan(&orphaned))
				require.Zero(t, orphaned)
			})
		}
	}
}

// TestNodeDiagnosticSetsDeletionRetainsOtherReferences covers every public node deletion path.
func TestNodeDiagnosticSetsDeletionRetainsOtherReferences(t *testing.T) {
	for _, operation := range []string{"nodes", "file", "scoped files", "repository"} {
		t.Run(operation, func(t *testing.T) {
			s := diagnosticTestStore(t)
			a, b := testEvictScope("a"), testEvictScope("b")
			removed := diagnosticScopedNode(a, "removed", "remove.go")
			shared := diagnosticScopedNode(a, "shared", "keep.go")
			other := diagnosticScopedNode(b, "other", "keep.go")
			for _, node := range []*basetypes.Node{removed, shared, other} {
				node.Meta = map[string]any{basetypes.MetaValueFlowDiagnostics: diagnosticSetFixture("shared")}
			}
			require.NoError(t, s.AddBatchContext(t.Context(), []*basetypes.Node{removed, shared, other}, nil))
			var err error
			switch operation {
			case "nodes":
				_, _, err = s.RemoveNodesByIDContext(t.Context(), []string{removed.ID})
			case "file":
				_, _, err = s.EvictFileContext(t.Context(), removed.FilePath)
			case "scoped files":
				_, _, err = s.InvalidateFilesContext(t.Context(), a, []string{removed.FilePath})
			case "repository":
				_, _, err = s.EvictRepoContext(t.Context(), scope.RepositoryScope{WorkspaceID: a.WorkspaceID, RepoPrefix: a.RepoPrefix})
			}
			require.NoError(t, err)
			got, err := s.GetNodeContext(t.Context(), removed.ID)
			require.NoError(t, err)
			require.Nil(t, got)
			if operation != "repository" {
				diagnosticRequireSetCount(t, s, 2)
				got, err = s.GetNodeContext(t.Context(), shared.ID)
				require.NoError(t, err)
				require.Equal(t, diagnosticMetaOracle(t, shared.Meta), got.Meta)
				_, _, err = s.RemoveNodesByIDContext(t.Context(), []string{shared.ID})
				require.NoError(t, err)
			}
			diagnosticRequireSetCount(t, s, 1)
			got, err = s.GetNodeContext(t.Context(), other.ID)
			require.NoError(t, err)
			require.Equal(t, diagnosticMetaOracle(t, other.Meta), got.Meta)
		})
	}
}

// TestNodeDiagnosticSetsFailedBatchRollsBack restores prior nodes, payloads and search projections.
func TestNodeDiagnosticSetsFailedBatchRollsBack(t *testing.T) {
	for _, shadow := range []bool{false, true} {
		t.Run(map[bool]string{false: "direct", true: "shadow"}[shadow], func(t *testing.T) {
			s := diagnosticTestStore(t)
			original := &basetypes.Node{ID: "a", Kind: basetypes.KindFunction, Name: "Originalword", Meta: map[string]any{basetypes.MetaValueFlowDiagnostics: diagnosticSetFixture("old")}}
			require.NoError(t, s.AddNodeContext(t.Context(), original))
			before, err := s.GetNodeContext(t.Context(), original.ID)
			require.NoError(t, err)
			nodes := []*basetypes.Node{
				{ID: "a", Kind: basetypes.KindFunction, Name: "Changedword", Meta: map[string]any{basetypes.MetaValueFlowDiagnostics: diagnosticSetFixture("new")}},
				{ID: "z", Kind: basetypes.KindFunction, Meta: map[string]any{basetypes.MetaValueFlowDiagnostics: diagnosticSetFixture("newer"), "invalid": make(chan struct{})}},
			}
			if shadow {
				require.NoError(t, s.BeginShadowLoadContext(t.Context()))
				require.Error(t, s.AddShadowBatchContext(t.Context(), nodes, nil))
				require.NoError(t, s.AbortShadowLoadContext(t.Context()))
			} else {
				require.Error(t, s.AddBatchContext(t.Context(), nodes, nil))
			}
			got, err := s.GetNodeContext(t.Context(), original.ID)
			require.NoError(t, err)
			require.Equal(t, before, got)
			diagnosticRequireSetCount(t, s, 1)
			var stored string
			require.NoError(t, s.db.QueryRow(`SELECT name FROM node_search_fts WHERE node_id = ?`, original.ID).Scan(&stored))
			require.Equal(t, original.Name, stored)
		})
	}
}

// TestNodeDiagnosticSetsCancellationDoesNotPublish retains the old reference on canceled writes.
func TestNodeDiagnosticSetsCancellationDoesNotPublish(t *testing.T) {
	s := diagnosticTestStore(t)
	node := &basetypes.Node{ID: "node", Kind: basetypes.KindFunction, Meta: map[string]any{basetypes.MetaValueFlowDiagnostics: diagnosticSetFixture("old")}}
	require.NoError(t, s.AddNodeContext(t.Context(), node))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	replacement := &basetypes.Node{ID: node.ID, Kind: basetypes.KindFunction, Meta: map[string]any{basetypes.MetaValueFlowDiagnostics: diagnosticSetFixture("new")}}
	require.ErrorIs(t, s.AddNodeContext(ctx, replacement), context.Canceled)
	got, err := s.GetNodeContext(t.Context(), node.ID)
	require.NoError(t, err)
	require.Equal(t, diagnosticMetaOracle(t, node.Meta), got.Meta)
	diagnosticRequireSetCount(t, s, 1)
	require.ErrorIs(t, s.WithContextReadSession(ctx, func(graph_store.ContextReader) error { t.Fatal("canceled callback ran"); return nil }), context.Canceled)
}

// TestNodeDiagnosticSetsGraphRewriteCollectsAtomically covers replacement, clearing and late rollback.
func TestNodeDiagnosticSetsGraphRewriteCollectsAtomically(t *testing.T) {
	for _, failDelete := range []bool{false, true} {
		t.Run(map[bool]string{false: "commit", true: "rollback"}[failDelete], func(t *testing.T) {
			s := diagnosticTestStore(t)
			codeScope := testEvictScope("rewrite")
			original := diagnosticScopedNode(codeScope, "original", "main.go")
			shared := diagnosticScopedNode(codeScope, "shared", "main.go")
			original.Meta = map[string]any{basetypes.MetaValueFlowDiagnostics: diagnosticSetFixture("old")}
			shared.Meta = original.Meta
			require.NoError(t, s.AddBatchContext(t.Context(), []*basetypes.Node{original, shared}, nil))
			before, err := s.GetNodeContext(t.Context(), original.ID)
			require.NoError(t, err)
			if failDelete {
				_, err := s.db.Exec(`CREATE TRIGGER reject_diagnostic_rewrite_delete BEFORE DELETE ON nodes
					BEGIN SELECT RAISE(ABORT, 'reject diagnostic rewrite delete'); END`)
				require.NoError(t, err)
			}
			replacement := *original
			replacement.Meta = map[string]any{basetypes.MetaValueFlowDiagnostics: diagnosticSetFixture("new")}
			revision := s.projectionRev.Load()
			err = s.ApplyGraphRewriteContext(t.Context(), graph_store.GraphRewrite{
				ExpectedRevision: revision, Nodes: []*basetypes.Node{&replacement}, RemoveNodeIDs: []string{shared.ID},
			})
			if failDelete {
				require.ErrorContains(t, err, "reject diagnostic rewrite delete")
				require.Equal(t, revision, s.projectionRev.Load())
				got, readErr := s.GetNodeContext(t.Context(), original.ID)
				require.NoError(t, readErr)
				require.Equal(t, before, got)
				got, readErr = s.GetNodeContext(t.Context(), shared.ID)
				require.NoError(t, readErr)
				require.NotNil(t, got)
				diagnosticRequireSetCount(t, s, 1)
				return
			}
			require.NoError(t, err)
			got, err := s.GetNodeContext(t.Context(), original.ID)
			require.NoError(t, err)
			require.Equal(t, diagnosticMetaOracle(t, replacement.Meta), got.Meta)
			diagnosticRequireSetCount(t, s, 1)
			removed, err := s.GetNodeContext(t.Context(), shared.ID)
			require.NoError(t, err)
			require.Nil(t, removed)
			replacement.Meta = map[string]any{"unrelated": "retained"}
			require.NoError(t, s.ApplyGraphRewriteContext(t.Context(), graph_store.GraphRewrite{
				ExpectedRevision: s.projectionRev.Load(), Nodes: []*basetypes.Node{&replacement},
			}))
			got, err = s.GetNodeContext(t.Context(), original.ID)
			require.NoError(t, err)
			require.Equal(t, replacement.Meta, got.Meta)
			diagnosticRequireSetCount(t, s, 0)
		})
	}
}

// TestNodeDiagnosticSetsCorruptionFailsClosed covers every canonical node-read surface.
func TestNodeDiagnosticSetsCorruptionFailsClosed(t *testing.T) {
	for _, corrupt := range []string{
		`DELETE FROM node_diagnostic_sets`,
		`UPDATE node_diagnostic_sets SET payload = x'5b'`,
		`UPDATE node_diagnostic_sets SET payload = x'5b5d'`,
		`UPDATE nodes SET diagnostic_digest = zeroblob(32)`,
	} {
		t.Run(corrupt, func(t *testing.T) {
			s := diagnosticTestStore(t)
			node := diagnosticScopedNode(testEvictScope("corrupt"), "Corrupt", "main.go")
			node.Meta = map[string]any{basetypes.MetaValueFlowDiagnostics: diagnosticSetFixture("old")}
			require.NoError(t, s.AddNodeContext(t.Context(), node))
			require.NoError(t, graph_store.AuditGraphContext(t.Context(), s))
			_, err := s.db.Exec(corrupt)
			require.NoError(t, err)
			_, err = s.GetNodeContext(t.Context(), node.ID)
			require.Error(t, err)
			_, err = s.AllNodesContext(t.Context())
			require.Error(t, err)
			_, err = s.QueryNodesContext(t.Context(), graph_store.NodeQuery{ScopeIDs: []string{node.ScopeID}})
			require.Error(t, err)
			err = s.WithContextReadSession(t.Context(), func(reader graph_store.ContextReader) error {
				_, readErr := reader.GetNodeContext(t.Context(), node.ID)
				return readErr
			})
			require.Error(t, err)
			require.Error(t, graph_store.AuditGraphContext(t.Context(), s))
		})
	}
}

// TestNodeDiagnosticSetsReadOwnership prevents shared mutable payloads from escaping the codec.
func TestNodeDiagnosticSetsReadOwnership(t *testing.T) {
	s := diagnosticTestStore(t)
	meta := map[string]any{basetypes.MetaValueFlowDiagnostics: diagnosticSetFixture("original")}
	require.NoError(t, s.AddBatchContext(t.Context(), []*basetypes.Node{{ID: "a", Meta: meta}, {ID: "b", Meta: meta}}, nil))
	first, err := s.GetNodeContext(t.Context(), "a")
	require.NoError(t, err)
	second, err := s.GetNodeContext(t.Context(), "b")
	require.NoError(t, err)
	first.Meta[basetypes.MetaValueFlowDiagnostics].([]any)[0].(map[string]any)["message"] = "mutated"
	require.Equal(t, diagnosticMetaOracle(t, meta), second.Meta)
	again, err := s.GetNodeContext(t.Context(), "a")
	require.NoError(t, err)
	require.Equal(t, diagnosticMetaOracle(t, meta), again.Meta)
}

// TestNodeDiagnosticSetsReadSnapshotRetainsCollectedPayload keeps node and payload in one snapshot.
func TestNodeDiagnosticSetsReadSnapshotRetainsCollectedPayload(t *testing.T) {
	s := diagnosticTestStore(t)
	node := &basetypes.Node{ID: "node", Meta: map[string]any{basetypes.MetaValueFlowDiagnostics: diagnosticSetFixture("old")}}
	require.NoError(t, s.AddNodeContext(t.Context(), node))
	err := s.WithContextReadSession(t.Context(), func(reader graph_store.ContextReader) error {
		before, err := reader.GetNodeContext(t.Context(), node.ID)
		if err != nil {
			return err
		}
		replacement := &basetypes.Node{ID: node.ID, Meta: map[string]any{basetypes.MetaValueFlowDiagnostics: diagnosticSetFixture("new")}}
		require.NoError(t, s.AddNodeContext(t.Context(), replacement))
		after, err := reader.GetNodeContext(t.Context(), node.ID)
		if err != nil {
			return err
		}
		require.Equal(t, before, after)
		return nil
	})
	require.NoError(t, err)
	latest, err := s.GetNodeContext(t.Context(), node.ID)
	require.NoError(t, err)
	require.Equal(t, diagnosticMetaOracle(t, map[string]any{basetypes.MetaValueFlowDiagnostics: diagnosticSetFixture("new")}), latest.Meta)
	diagnosticRequireSetCount(t, s, 1)
}

// diagnosticTestStore opens an independent WAL database for transactional regression tests.
func diagnosticTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "diagnostics.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, s.Close()) })
	return s
}

// diagnosticSetFixture retains order, duplicates and differing counts as independent evidence.
func diagnosticSetFixture(message string) []basetypes.StageDiagnostic {
	first := basetypes.StageDiagnostic{Code: basetypes.GapOpaqueValueFlow, Message: message, FilePath: "main.go", Symbol: "Run", NodeID: "operation", Line: 7, Column: 9, Count: 2}
	second := first
	second.Count = 5
	return []basetypes.StageDiagnostic{first, second, first}
}

// diagnosticMetaOracle preserves the original codec's exact Go types and null handling.
func diagnosticMetaOracle(t *testing.T, meta map[string]any) map[string]any {
	t.Helper()
	encoded, err := encodeMeta(meta)
	require.NoError(t, err)
	decoded, err := decodeMeta(encoded)
	require.NoError(t, err)
	return decoded
}

// diagnosticScopedNode reuses the package's canonical scope fixture and identity constructor.
func diagnosticScopedNode(codeScope scope.CodeScope, name, file string) *basetypes.Node {
	return canonicalSQLiteTestNode(&basetypes.Node{Kind: basetypes.KindFunction, Name: name, QualName: name, FilePath: file, Language: basetypes.LanguageGo,
		WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix, ProjectID: codeScope.ProjectID, ScopeID: codeScope.ScopeID})
}

// diagnosticRequireSetCount asserts live content-set cardinality after committed mutations.
func diagnosticRequireSetCount(t *testing.T, s *Store, want int) {
	t.Helper()
	var count int
	require.NoError(t, s.db.QueryRow(`SELECT COUNT(*) FROM node_diagnostic_sets`).Scan(&count))
	require.Equal(t, want, count)
}
