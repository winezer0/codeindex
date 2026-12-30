package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/parser/basetypes"
)

// TestGoCallConstraintsPreserveActualTargets exercises source extraction, resolution and both storage backends.
func TestGoCallConstraintsPreserveActualTargets(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			root, err := testfixture.Path("others/go-call-constraints")
			require.NoError(t, err)
			var store graph_store.ContextGraphWriter = graph_memory.New()
			databasePath := filepath.Join(t.TempDir(), "calls.sqlite")
			if backend == "sqlite" {
				db, err := graph_sqlite.Open(databasePath)
				require.NoError(t, err)
				t.Cleanup(func() { require.NoError(t, db.Close()) })
				store = db
			}
			cfg := indexer.DefaultConfig()
			cfg.CrashIsolation, cfg.EnableLSP, cfg.EnableSemanticPhase = false, false, false
			cfg.MaxWorkers = 1
			idx, err := indexer.New(store, indexer.NewRegistry(), cfg, nil)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, idx.Close()) })
			result, err := idx.IndexCtx(t.Context(), root)
			require.NoError(t, err)
			require.Empty(t, result.FailedFiles)
			for _, phase := range []string{"initial", "incremental", "reopened"} {
				if phase == "incremental" {
					result, err := idx.ReindexFilesContext(t.Context(), root, []string{"calls.go"})
					require.NoError(t, err)
					require.Empty(t, result.FailedFiles)
				}
				if phase == "reopened" && backend == "sqlite" {
					require.NoError(t, idx.Close())
					require.NoError(t, store.(*graph_sqlite.Store).Close())
					db, err := graph_sqlite.OpenReadOnlyValidated(databasePath)
					require.NoError(t, err)
					t.Cleanup(func() { require.NoError(t, db.Close()) })
					store = db
				}
				nodes := map[string]*basetypes.Node{}
				for _, node := range testutil.AllNodes(t, t.Context(), store) {
					nodes[node.ID] = node
				}
				seen := map[string]bool{}
				for _, edge := range testutil.AllEdges(t, t.Context(), store) {
					caller := nodes[edge.From]
					if edge.Kind != basetypes.EdgeCalls || caller == nil {
						continue
					}
					target := basetypes.ToNodeFromID(edge.To)
					name := target.Name
					if name == "" {
						name = target.Method
					}
					key := caller.Name + ":" + name
					if caller.Kind == basetypes.KindClosure && caller.TypeName == "CapturedQuery" {
						key = "CapturedQuery:" + name
					}
					if caller.Kind == basetypes.KindClosure && caller.TypeName == "CapturedCrossQuery" {
						key = "CapturedCrossQuery:" + name
					}
					if key == "CapturedCrossQuery:Query" {
						require.False(t, basetypes.IsUnresolvedTarget(edge.To), "available project declarations must bind the actual receiver")
						require.Equal(t, "facts", target.PkgName)
						require.Equal(t, "Store", target.TypeName)
						require.Equal(t, "store.go", filepath.Base(target.FilePath))
					}
					badPackages := map[string][]string{
						"HelperTokens:Do": {"net/http"}, "LinesOf:Do": {"net/http"},
						"Close:Do": {"net/http"}, "ByteReader:NewReader": {"archive/tar", "compress/gzip"},
						"TextJoin:Join": {"factpath"}, "QueryNodes:Next": {"archive/tar", "database/sql"},
						"StoreQuery:Query":         {"database/sql"},
						"CapturedQuery:Query":      {"database/sql"},
						"CapturedCrossQuery:Query": {"database/sql"},
					}
					if bad, ok := badPackages[key]; ok {
						seen[key] = true
						for _, pkg := range bad {
							require.NotEqual(t, pkg, target.PkgName, key)
						}
						if key == "QueryNodes:Next" {
							require.True(t, basetypes.IsUnresolvedTarget(edge.To), "unknown dependency target must remain unresolved")
							evidence, err := basetypes.DecodeCandidateEvidence(edge.Meta[basetypes.MetaCandidateEvidence])
							require.NoError(t, err)
							require.NotEmpty(t, evidence, "missing dependency information must not silently delete hypotheses")
							continue
						}
						evidence, err := basetypes.DecodeCandidateEvidence(edge.Meta[basetypes.MetaCandidateEvidence])
						require.NoError(t, err)
						for _, item := range evidence {
							node := nodes[item.CandidateID]
							require.NotNil(t, node)
							for _, pkg := range bad {
								require.NotEqual(t, pkg, node.PkgName, key+" candidate "+node.QualName)
							}
						}
					}
					if key == "WrapperDo:Do" {
						seen[key] = true
						if target.PkgName != "net/http" {
							require.True(t, basetypes.IsUnresolvedTarget(edge.To))
							evidence, err := basetypes.DecodeCandidateEvidence(edge.Meta[basetypes.MetaCandidateEvidence])
							require.NoError(t, err)
							found := false
							for _, item := range evidence {
								node := nodes[item.CandidateID]
								if node != nil && node.PkgName == "net/http" && node.TypeName == "Client" && node.Name == "Do" {
									found = true
								}
							}
							require.True(t, found, "an unavailable embedded parent must not eliminate a valid method hypothesis")
						}
					}
					positive := map[string]string{"ArchiveNext:Next": "archive/tar", "DatabaseQuery:Query": "database/sql", "HttpDo:Do": "net/http"}
					if pkg, ok := positive[key]; ok {
						seen[key] = true
						require.Equal(t, pkg, target.PkgName, key)
					}
				}
				for _, key := range []string{"HelperTokens:Do", "LinesOf:Do", "Close:Do", "ByteReader:NewReader", "TextJoin:Join", "QueryNodes:Next", "StoreQuery:Query", "CapturedQuery:Query", "CapturedCrossQuery:Query", "ArchiveNext:Next", "DatabaseQuery:Query", "HttpDo:Do", "WrapperDo:Do"} {
					require.True(t, seen[key], "missing call %s", key)
				}
			}
		})
	}
}
