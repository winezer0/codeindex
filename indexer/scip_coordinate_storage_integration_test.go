package indexer_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
	"github.com/winezer0/semantic/scip"
	"github.com/winezer0/semantic/scipclient"
)

type scipPersistedPosition struct {
	From       string
	To         string
	Kind       basetypes.EdgeKind
	SourceFile string
	Line       int
	SourceCol  int
	Origin     string
}

func TestSCIPCoordinatesPersistConsistentlyAcrossGraphBackends(t *testing.T) {
	fixtureBinary := buildSCIPProcessFixture(t)
	validSource := "package main\nfunc Caller() { _ = \"🚀\"; target() }\nfunc Target() {}\n"
	testCases := []struct {
		name       string
		document   scipclient.SCIPDocument
		callerLine int
		targetLine int
		wantColumn int
		wantError  string
	}{
		{
			name:       "valid UTF-16 occurrence writes public byte column",
			callerLine: 2,
			targetLine: 3,
			wantColumn: 29,
			document: scipclient.SCIPDocument{
				RelativePath:     "main.go",
				Text:             validSource,
				PositionEncoding: scipclient.SCIPPositionEncodingUTF16,
				Occurrences: []scipclient.SCIPOccurrence{
					{Range: []int32{1, 5, 1, 11}, Symbol: "main.Caller()", SymbolRoles: scipclient.SymbolRole_Definition},
					{Range: []int32{2, 5, 2, 11}, Symbol: "main.Target()", SymbolRoles: scipclient.SymbolRole_Definition},
					{Range: []int32{1, 26, 1, 32}, Symbol: "main.Target()", SymbolRoles: scipclient.SymbolRole_Reference | scipclient.SymbolRole_Call},
				},
			},
		},
		{
			name:       "malformed definition without source snapshot is rejected",
			callerLine: 1,
			targetLine: 1,
			wantError:  "enrich from SCIP index: invalid SCIP occurrence range in main.go for main.Target()",
			document: scipclient.SCIPDocument{
				RelativePath:     "main.go",
				PositionEncoding: scipclient.SCIPPositionEncodingUTF16,
				Occurrences: []scipclient.SCIPOccurrence{{
					Range: []int32{0, -1, 0, 2}, Symbol: "main.Target()", SymbolRoles: scipclient.SymbolRole_Definition,
				}},
			},
		},
		{
			name:       "out-of-range unspecified reference is rejected",
			callerLine: 1,
			targetLine: 1,
			wantError:  "enrich from SCIP index: convert SCIP occurrence range in main.go for main.Target(): invalid source coordinate",
			document: scipclient.SCIPDocument{
				RelativePath: "main.go",
				Text:         "target",
				Occurrences: []scipclient.SCIPOccurrence{
					{Range: []int32{0, 0, 0, 6}, Symbol: "main.Target()", SymbolRoles: scipclient.SymbolRole_Definition},
					{Range: []int32{0, 9, 0, 10}, Symbol: "main.Target()", SymbolRoles: scipclient.SymbolRole_Reference | scipclient.SymbolRole_Call},
				},
			},
		},
	}

	backends := []string{"memory", "sqlite"}
	results := make(map[string]scipPersistedPosition, len(backends))
	for _, backend := range backends {
		t.Run(backend, func(t *testing.T) {
			for _, test := range testCases {
				t.Run(test.name, func(t *testing.T) {
					indexPath := writeSCIPFixtureIndex(t, test.document)
					repoRoot := t.TempDir()
					store, databasePath, closeStore := openSCIPCoordinateStore(t, backend)
					defer func() {
						if err := closeStore(); err != nil {
							t.Errorf("close graph store: %v", err)
						}
					}()

					callerID := addSCIPCoordinateNode(t, store, "Caller", "main.go", test.callerLine)
					addSCIPCoordinateNode(t, store, "Target", "main.go", test.targetLine)
					provider := scip.NewProvider(fixtureBinary, []string{"-mode", "scip-input", "-index-input", indexPath}, []string{"go"}, 30, nil)
					result, err := provider.Enrich(t.Context(), store, repoRoot)
					if test.wantError != "" {
						require.EqualError(t, err, test.wantError)
						require.Nil(t, result)
					} else {
						require.NoError(t, err)
						require.Equal(t, 1, result.EdgesAdded)
						require.Equal(t, 2, result.SymbolsCovered)
					}

					if backend == "sqlite" {
						require.NoError(t, closeStore())
						reopened, err := graph_sqlite.Open(databasePath)
						require.NoError(t, err)
						store = reopened
						closeStore = reopened.Close
					}
					edges, err := store.AllEdgesContext(t.Context())
					require.NoError(t, err)
					if test.wantError != "" {
						require.Empty(t, edges, "failed SCIP enrichment must not persist partial edges")
						return
					}

					require.Len(t, edges, 1)
					edge := edges[0]
					position := scipPersistedPosition{
						From: edge.From, To: edge.To, Kind: edge.Kind, SourceFile: edge.SourceFile,
						Line: edge.Line, SourceCol: edge.SourceCol, Origin: edge.Origin,
					}
					require.Equal(t, callerID, position.From)
					require.Equal(t, basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Target", FilePath: "main.go", IsResolved: true}.ToNodeID(), position.To)
					require.Equal(t, basetypes.EdgeCalls, position.Kind)
					require.Equal(t, "main.go", position.SourceFile)
					require.Equal(t, 2, position.Line)
					require.Equal(t, test.wantColumn, position.SourceCol)
					require.Equal(t, basetypes.OriginLSPResolved, position.Origin)
					results[backend] = position
				})
			}
		})
	}
	require.Equal(t, results["memory"], results["sqlite"], "Memory and reopened SQLite must retain identical SCIP edge positions")
}

func buildSCIPProcessFixture(t *testing.T) string {
	t.Helper()
	_, testFile, _, ok := runtime.Caller(0)
	require.True(t, ok)
	fixtureSource := filepath.Join(filepath.Dir(testFile), "..", "..", "vulndemo", "others", "process-lifecycle", "main.go")
	binary := filepath.Join(t.TempDir(), "scip-process-fixture.exe")
	command := exec.CommandContext(t.Context(), "go", "build", "-o", binary, fixtureSource)
	output, err := command.CombinedOutput()
	require.NoError(t, err, string(output))
	return binary
}

func writeSCIPFixtureIndex(t *testing.T, document scipclient.SCIPDocument) string {
	t.Helper()
	data, err := json.Marshal(scipclient.SCIPIndex{Documents: []scipclient.SCIPDocument{document}})
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "index.json")
	require.NoError(t, os.WriteFile(path, data, 0o600))
	return path
}

func openSCIPCoordinateStore(t *testing.T, backend string) (memstore.ContextStore, string, func() error) {
	t.Helper()
	if backend == "memory" {
		return graph_memory.New(), "", func() error { return nil }
	}
	path := filepath.Join(t.TempDir(), "scip-coordinate.sqlite")
	store, err := graph_sqlite.Open(path)
	require.NoError(t, err)
	return store, path, store.Close
}

func addSCIPCoordinateNode(t *testing.T, store memstore.ContextStore, name, file string, line int) string {
	t.Helper()
	id := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: name, FilePath: file, IsResolved: true}.ToNodeID()
	node := &basetypes.Node{ID: id, Kind: basetypes.KindFunction, Name: name, FilePath: file, StartLine: line, EndLine: line, Language: "go"}
	require.NoError(t, store.AddNodeContext(t.Context(), node))
	return id
}
