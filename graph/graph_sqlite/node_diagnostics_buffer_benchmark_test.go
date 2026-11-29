package graph_sqlite

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// insertNodeLockedFrozenH30 retains the pre-scratch complete node write for comparison.
func (s *Store) insertNodeLockedFrozenH30(ctx context.Context, writer *nodeWriteStatements, n *basetypes.Node) error {
	basetypes.NormalizeNodeLocation(n)
	if err := graph_store.NormalizePersistedAccessScopes(n); err != nil {
		return err
	}
	sig, vis, doc, blobMeta := extractPromotedMeta(n.Meta)
	metaBlob, diagnosticDigest, err := writer.encodeMetaFrozenH30(ctx, n.ScopeID, n.ID, blobMeta)
	if err != nil {
		return err
	}
	var argCount any
	if n.ArgCount != nil {
		argCount = n.ArgCount.String()
	}
	boundaryBlob, err := encodeAccessScopes(n.AccessScopes)
	if err != nil {
		return err
	}
	_, err = writer.node.ExecContext(ctx,
		n.ID, string(n.Kind), n.Name, n.QualName, n.FilePath,
		n.StartLine, n.StartCol, n.EndLine, n.EndCol, n.Language,
		n.ModuleClass, n.ResolutionState, n.DeclarationOrigin, n.CallBoundaryKind,
		n.RepoPrefix, n.PkgName, n.UnitID, n.UnitKind, n.WorkspaceID, n.ProjectID, n.ScopeID, n.TypeName, n.Ecosys, argCount,
		sig, vis, doc, metaBlob, boundaryBlob, string(n.AccessScopeState), diagnosticDigest,
	)
	return err
}

// h30BenchNodes constructs fixed node batches outside all measured iterations.
func h30BenchNodes(shape string) []*basetypes.Node {
	count := 32
	if shape == "over_limit" {
		count = 2
	}
	nodes := make([]*basetypes.Node, 0, count)
	message := strings.Repeat("diagnostic <tag>& ??\n", 24)
	if shape == "repeated_64KiB" {
		message = strings.Repeat("diagnostic text ", 4096)
	}
	shared := diagnosticSetFixture(message)
	for index := 0; index < count; index++ {
		node := &basetypes.Node{
			ID: fmt.Sprintf("node-%03d", index), Kind: basetypes.KindFunction,
			Name: fmt.Sprintf("Run%03d", index), QualName: fmt.Sprintf("service.Run%03d", index),
			FilePath: "main.go", Language: basetypes.LanguageGo, StartLine: 1, EndLine: 9,
			Meta: map[string]any{basetypes.MetaSignature: "Run(input string) error", basetypes.MetaVisibility: "public", basetypes.MetaDoc: "Writes one complete diagnostic reference.", "ordinary": map[string]any{"enabled": true, "count": 7}},
		}
		switch shape {
		case "repeated", "repeated_64KiB":
			node.Meta[basetypes.MetaValueFlowDiagnostics] = shared
		case "unique":
			node.Meta[basetypes.MetaValueFlowDiagnostics] = diagnosticSetFixture(fmt.Sprintf("%03d:%s", index, message))
		case "over_limit":
			node.Meta[basetypes.MetaValueFlowDiagnostics] = diagnosticSetFixture(fmt.Sprintf("%03d:%s", index, strings.Repeat("x", nodeDiagnosticBufferLimit+1)))
		}
		nodes = append(nodes, node)
	}
	return nodes
}

// h30BenchOpen creates the real SQLite schema and prepared production node statement.
func h30BenchOpen(tb testing.TB) *Store {
	tb.Helper()
	store, err := Open(":memory:")
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() {
		if err := store.Close(); err != nil {
			tb.Error(err)
		}
	})
	return store
}

// h30BenchSnapshot captures every persisted node, diagnostic and search-index column.
func h30BenchSnapshot(tb testing.TB, tx *sql.Tx) map[string][][]any {
	tb.Helper()
	result := make(map[string][][]any)
	for _, table := range []struct{ name, order string }{{"nodes", "id"}, {"node_diagnostic_sets", "scope_id, digest"}, {"node_search_fts", "node_id"}} {
		rows, err := tx.QueryContext(context.Background(), "SELECT * FROM "+table.name+" ORDER BY "+table.order)
		if err != nil {
			tb.Fatal(err)
		}
		columns, err := rows.Columns()
		if err != nil {
			if closeErr := rows.Close(); closeErr != nil {
				tb.Error(closeErr)
			}
			tb.Fatal(err)
		}
		for rows.Next() {
			values := make([]any, len(columns))
			pointers := make([]any, len(columns))
			for index := range values {
				pointers[index] = &values[index]
			}
			if err := rows.Scan(pointers...); err != nil {
				if closeErr := rows.Close(); closeErr != nil {
					tb.Error(closeErr)
				}
				tb.Fatal(err)
			}
			for index, value := range values {
				if blob, ok := value.([]byte); ok {
					values[index] = bytes.Clone(blob)
				}
			}
			result[table.name] = append(result[table.name], values)
		}
		if err := rows.Err(); err != nil {
			tb.Error(err)
		}
		if err := rows.Close(); err != nil {
			tb.Error(err)
		}
	}
	return result
}

// h30BenchWriteBatch measures prepare, encoding, hashing, binding, SQL and rollback together.
func h30BenchWriteBatch(tb testing.TB, store *Store, nodes []*basetypes.Node, legacy, inspect bool) map[string][][]any {
	tb.Helper()
	store.writeMu.Lock()
	defer store.writeMu.Unlock()
	ctx := context.Background()
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		tb.Fatal(err)
	}
	defer func() {
		if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
			tb.Error(err)
		}
	}()
	stmt := tx.StmtContext(ctx, store.stmtInsertNode)
	defer func() {
		if err := stmt.Close(); err != nil {
			tb.Error(err)
		}
	}()
	writer, err := prepareNodeWriteStatements(ctx, tx, stmt)
	if err != nil {
		tb.Fatal(err)
	}
	defer func() {
		if err := writer.Close(); err != nil {
			tb.Error(err)
		}
	}()
	for _, node := range nodes {
		if legacy {
			err = store.insertNodeLockedFrozenH30(ctx, writer, node)
		} else {
			err = store.insertNodeLocked(ctx, writer, node)
		}
		if err != nil {
			tb.Fatal(err)
		}
	}
	if inspect {
		return h30BenchSnapshot(tb, tx)
	}
	return nil
}

// BenchmarkNodeDiagnosticBufferH30 compares complete transactional node writes on identical batches.
func BenchmarkNodeDiagnosticBufferH30(b *testing.B) {
	for _, shape := range []string{"repeated", "repeated_64KiB", "unique", "absent", "over_limit"} {
		b.Run(shape, func(b *testing.B) {
			nodes := h30BenchNodes(shape)
			oldStore, newStore := h30BenchOpen(b), h30BenchOpen(b)
			want := h30BenchWriteBatch(b, oldStore, nodes, true, true)
			got := h30BenchWriteBatch(b, newStore, nodes, false, true)
			if !reflect.DeepEqual(got, want) {
				b.Fatal("complete node, diagnostic or search-index rows differ")
			}
			for _, legacy := range []bool{true, false} {
				name := "scratch"
				store := newStore
				if legacy {
					name, store = "legacy", oldStore
				}
				b.Run(name, func(b *testing.B) {
					b.ReportAllocs()
					b.ResetTimer()
					for range b.N {
						h30BenchWriteBatch(b, store, nodes, legacy, false)
					}
					b.StopTimer()
					b.ReportMetric(float64(len(nodes)), "nodes/op")
				})
			}
		})
	}
}

// h30ExpectedStoredMeta computes independent Marshal bytes before any production write.
func h30ExpectedStoredMeta(t *testing.T, node *basetypes.Node) [][]byte {
	t.Helper()
	_, _, _, meta := extractPromotedMeta(node.Meta)
	rest := make(map[string]any, len(meta))
	for key, value := range meta {
		if key != basetypes.MetaValueFlowDiagnostics {
			rest[key] = value
		}
	}
	blob, err := encodeMeta(rest)
	if err != nil {
		t.Fatal(err)
	}
	value, present := meta[basetypes.MetaValueFlowDiagnostics]
	if !present {
		return [][]byte{blob, nil, nil}
	}
	payload, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(payload)
	return [][]byte{blob, digest[:], payload}
}

// h30RequireStoredMeta verifies original bytes and digests after scratch reuse and caller mutation.
func h30RequireStoredMeta(t *testing.T, store *Store, nodeID string, want [][]byte) {
	t.Helper()
	var meta, digest, payload []byte
	err := store.db.QueryRow(`SELECT n.meta, n.diagnostic_digest, d.payload FROM nodes n
		LEFT JOIN node_diagnostic_sets d ON d.scope_id=n.scope_id AND d.digest=n.diagnostic_digest WHERE n.id=?`, nodeID).Scan(&meta, &digest, &payload)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual([][]byte{meta, digest, payload}, want) {
		t.Fatalf("stored metadata differs for %s: meta=%q digest=%x payload length=%d", nodeID, meta, digest, len(payload))
	}
}

// TestNodeDiagnosticBufferBatchOwnershipH30 exercises the real batch writer and persisted reads.
func TestNodeDiagnosticBufferBatchOwnershipH30(t *testing.T) {
	// This deterministic write-ownership regression remains a correctness gate in short mode.
	store := h30BenchOpen(t)
	mutable := map[string]any{"message": "before <>& ??\n", "extra": []any{json.Number("9007199254740993"), true}}
	large := strings.Repeat("L", nodeDiagnosticBufferLimit+1)
	nodes := []*basetypes.Node{
		{ID: "node-001", Kind: basetypes.KindFunction, Meta: map[string]any{basetypes.MetaValueFlowDiagnostics: mutable, "ordinary": "kept"}},
		{ID: "node-002", Kind: basetypes.KindFunction, Meta: map[string]any{basetypes.MetaValueFlowDiagnostics: large}},
		{ID: "node-003", Kind: basetypes.KindFunction, Meta: map[string]any{basetypes.MetaValueFlowDiagnostics: diagnosticSetFixture("small after large")}},
		{ID: "node-004", Kind: basetypes.KindFunction, Meta: map[string]any{basetypes.MetaValueFlowDiagnostics: mutable}},
		{ID: "node-005", Kind: basetypes.KindFunction, Meta: map[string]any{"ordinary": "no diagnostic"}},
	}
	want := make(map[string][][]byte, len(nodes)+1)
	decoded := make(map[string]map[string]any, len(nodes)+1)
	for _, node := range nodes {
		want[node.ID] = h30ExpectedStoredMeta(t, node)
		decoded[node.ID] = diagnosticMetaOracle(t, node.Meta)
	}
	if err := store.AddBatchContext(context.Background(), nodes, nil); err != nil {
		t.Fatal(err)
	}
	mutable["message"] = "after"
	mutable["extra"].([]any)[0] = 17
	later := &basetypes.Node{ID: "node-006", Kind: basetypes.KindFunction, Meta: map[string]any{basetypes.MetaValueFlowDiagnostics: mutable}}
	want[later.ID] = h30ExpectedStoredMeta(t, later)
	decoded[later.ID] = diagnosticMetaOracle(t, later.Meta)
	if err := store.AddBatchContext(context.Background(), []*basetypes.Node{later}, nil); err != nil {
		t.Fatal(err)
	}
	nodes = append(nodes, later)
	for _, node := range nodes {
		h30RequireStoredMeta(t, store, node.ID, want[node.ID])
		got, err := store.GetNodeContext(context.Background(), node.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got == nil || !reflect.DeepEqual(got.Meta, decoded[node.ID]) {
			t.Fatalf("persisted read changed metadata for %s", node.ID)
		}
	}
}
