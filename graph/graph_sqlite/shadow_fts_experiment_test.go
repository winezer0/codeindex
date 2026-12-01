package graph_sqlite

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
)

// experimentDeferFTS temporarily defers search projection inside an unpublished test transaction.
func experimentDeferFTS(ctx context.Context, store *Store) (func() error, error) {
	rows, err := store.shadowTx.QueryContext(ctx, `SELECT sql FROM sqlite_master WHERE name IN ('nodes_search_ai','nodes_search_ad','nodes_search_au') ORDER BY name`)
	if err != nil {
		return nil, err
	}
	var triggers []string
	for rows.Next() {
		var statement string
		if err := rows.Scan(&statement); err != nil {
			rows.Close()
			return nil, err
		}
		triggers = append(triggers, statement)
	}
	err = rows.Err()
	closeErr := rows.Close()
	if err != nil {
		return nil, err
	}
	if closeErr != nil {
		return nil, closeErr
	}
	if len(triggers) != 3 {
		return nil, fmt.Errorf("expected three search triggers, got %d", len(triggers))
	}
	if _, err := store.shadowTx.ExecContext(ctx, `DROP TRIGGER nodes_search_ai; DROP TRIGGER nodes_search_ad; DROP TRIGGER nodes_search_au;`); err != nil {
		return nil, err
	}
	return func() error {
		if _, err := store.shadowTx.ExecContext(ctx, `INSERT INTO node_search_fts(node_id,repo_prefix,kind,language,name,qual_name,file_path,doc) SELECT id,repo_prefix,kind,language,name,qual_name,file_path,COALESCE(doc,'') FROM nodes ORDER BY id`); err != nil {
			return err
		}
		for _, statement := range triggers {
			if _, err := store.shadowTx.ExecContext(ctx, statement); err != nil {
				return err
			}
		}
		return nil
	}, nil
}

// TestExperimentalFTSProjectionParity verifies the experimental projection and schema against normal writes.
func TestExperimentalFTSProjectionParity(t *testing.T) {
	normal, _ := h24PrivateStore(t)
	bulk, _ := h24PrivateStore(t)
	for _, store := range []*Store{normal, bulk} {
		require.NoError(t, store.BeginShadowLoadContext(t.Context()))
		var restore func() error
		if store == bulk {
			var err error
			restore, err = experimentDeferFTS(t.Context(), store)
			require.NoError(t, err)
		}
		h24WriteShadowFacts(t, store, h24ShadowFacts())
		if restore != nil {
			require.NoError(t, restore())
		}
		require.NoError(t, store.FinishShadowLoadContext(t.Context()))
	}
	require.Equal(t, h24Schema(t, normal.db), h24Schema(t, bulk.db))
	require.Equal(t, h24Snapshot(t, normal), h24Snapshot(t, bulk))
	query := graph_store.SymbolQuery{Query: "Answer", Limit: 20}
	want, err := normal.SearchSymbolsContext(t.Context(), query)
	require.NoError(t, err)
	got, err := bulk.SearchSymbolsContext(t.Context(), query)
	require.NoError(t, err)
	require.NotEmpty(t, want)
	require.Equal(t, want, got)
}

// BenchmarkExperimentalFTSPublication includes all private node publication and projection work.
func BenchmarkExperimentalFTSPublication(b *testing.B) {
	for _, bulk := range []bool{false, true} {
		b.Run(fmt.Sprintf("bulk=%t", bulk), func(b *testing.B) {
			nodes, _ := shadowBenchmarkRows(10000)
			for _, node := range nodes {
				node.Meta = map[string]any{"doc": strings.Repeat("controller handler request response value ", 8)}
			}
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				store, err := OpenNewPrivateWithOptions(filepath.Join(b.TempDir(), "private.sqlite"), OpenOptions{})
				require.NoError(b, err)
				require.NoError(b, store.BeginShadowLoadContext(b.Context()))
				var restore func() error
				if bulk {
					restore, err = experimentDeferFTS(b.Context(), store)
					require.NoError(b, err)
				}
				require.NoError(b, store.AddShadowBatchContext(b.Context(), nodes, nil))
				if restore != nil {
					require.NoError(b, restore())
				}
				require.NoError(b, store.FinishShadowLoadContext(b.Context()))
				require.NoError(b, store.Close())
			}
		})
	}
}
