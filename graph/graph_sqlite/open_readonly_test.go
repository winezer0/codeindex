package graph_sqlite

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/analysiscontract"
	graph_store "github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/scope"

	"github.com/winezer0/parser/basetypes"
)

func TestOpenReadOnlyUsesNativeReader(t *testing.T) {
	path := filepath.Join(t.TempDir(), "codeindex.sqlite")
	writer, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
	if err != nil {
		_ = writer.Close()
		t.Fatal(err)
	}
	if err := writer.SetRepoIndexStateContext(context.Background(), graph_store.RepoIndexState{
		ScopeID: scopeID, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".",
		ExtractorVersions: analysiscontract.ContractSnapshot(),
	}); err != nil {
		_ = writer.Close()
		t.Fatal(err)
	}
	if err := writer.AddNodeContext(context.Background(), &basetypes.Node{
		ID: "n1", WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".", ScopeID: scopeID,
		Kind: basetypes.KindFunction, Name: "Handler", FilePath: "handler.go",
	}); err != nil {
		_ = writer.Close()
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	reader, err := OpenReadOnly(filepath.ToSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	if node := graph_testutil.Node(t, context.Background(), reader, "n1"); node == nil || node.Name != "Handler" {
		t.Fatalf("read-only node = %#v", node)
	}
}

func TestOpenReadOnlyRequiresCurrentSearchIndex(t *testing.T) {
	path := filepath.Join(t.TempDir(), "codeindex.sqlite")
	writer, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`DROP TRIGGER nodes_search_ai`,
		`DROP TRIGGER nodes_search_ad`,
		`DROP TRIGGER nodes_search_au`,
		`DROP TABLE node_search_fts`,
	} {
		if _, err := writer.db.Exec(statement); err != nil {
			_ = writer.Close()
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenReadOnly(filepath.ToSlash(path)); err == nil {
		t.Fatal("OpenReadOnly should reject a database without the current FTS index")
	}
}
