package crossrepo

import (
	"context"
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/parser/basetypes"
)

func TestResolveAllPersistsCrossRepoAttributes(t *testing.T) {
	ctx := context.Background()
	store, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "crossrepo.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	provider := &basetypes.Node{ID: "repo-a/process", Kind: basetypes.KindFunction, Name: "Process", PkgName: "repo-a", WorkspaceID: "workspace"}
	provider2 := &basetypes.Node{ID: "repo-c/process", Kind: basetypes.KindFunction, Name: "Process", PkgName: "repo-c", WorkspaceID: "workspace"}
	caller := &basetypes.Node{ID: "repo-b/caller", Kind: basetypes.KindFunction, Name: "Caller", PkgName: "repo-b", WorkspaceID: "workspace"}
	edge := &basetypes.Edge{
		From: caller.ID,
		To:   basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Process", IsResolved: false}.ToNodeID(),
		Kind: basetypes.EdgeCalls,
	}
	if err := store.AddBatchContext(ctx, []*basetypes.Node{provider, provider2, caller}, []*basetypes.Edge{edge}); err != nil {
		t.Fatal(err)
	}
	resolver := NewCrossRepoResolver(store)
	resolver.SetWorkspaceMembership(func(string) string { return "workspace" })
	if count, err := resolver.ResolveAll(ctx); err != nil || count != 1 {
		t.Fatalf("ResolveAll = %d, %v", count, err)
	}
	got := graph_testutil.OutEdges(t, ctx, store, caller.ID)[0]
	if (got.To != provider.ID && got.To != provider2.ID) || !got.CrossRepo || got.Confidence == 0 || got.Origin != basetypes.OriginTextMatched {
		t.Fatalf("persisted cross-repo edge = %#v", got)
	}
	if got.Meta[basetypes.MetaCandidateCount] != float64(2) && got.Meta[basetypes.MetaCandidateCount] != 2 {
		t.Fatalf("persisted cross-repo meta = %#v", got.Meta)
	}
}
