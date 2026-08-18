package resolver

import (
	"context"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

	"github.com/winezer0/parser/basetypes"
)

// TestResolveMethodCall_FromFactoryReturnBindsSQLDB verifies receiver inference from an unresolved method target.
func TestResolveMethodCall_FromFactoryReturnBindsSQLDB(t *testing.T) {
	store := newTestStore()
	caller := makeNode("fn_handler", basetypes.KindFunction, "BadQueryUser", "pkg/handler.go", "unsafe")
	db := makeNode("local_db", basetypes.KindLocal, "db", "pkg/handler.go", "unsafe")
	open := &basetypes.Node{
		ID:       "stdlib_sql_open",
		Kind:     basetypes.KindFunction,
		Name:     "Open",
		PkgName:  "database/sql",
		Language: basetypes.LanguageGo,
		Source:   basetypes.SourceStd,
	}
	queryTarget := basetypes.ToNode{
		NodeKind:    basetypes.KindMethod,
		Name:        "QueryContext",
		Method:      "QueryContext",
		PkgName:     "unsafe",
		Language:    basetypes.LanguageGo,
		IsResolved:  false,
		RepoPrefix:  caller.RepoPrefix,
		WorkspaceID: caller.WorkspaceID,
		ProjectID:   caller.ProjectID,
	}
	call := makeEdge(caller.ID, queryTarget.ToNodeID(), basetypes.EdgeCalls)
	call.SourceFile = "pkg/handler.go"
	call.Line = 22
	call.Origin = basetypes.OriginASTInferred
	call.Confidence = 0.85
	returnsTo := makeEdge(open.ID, db.ID, basetypes.EdgeReturnsTo)
	returnsTo.SourceFile = "pkg/handler.go"
	returnsTo.Line = 12

	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{caller, db, open},
		[]*basetypes.Edge{
			{From: db.ID, To: caller.ID, Kind: basetypes.EdgeMemberOf, SourceFile: "pkg/handler.go", Line: 12},
			returnsTo,
			call,
		},
	)

	if count := mustResolveAll(t, New(store)); count == 0 {
		t.Fatal("expected factory receiver resolution")
	}
	resolved := graph_testutil.OutEdges(t, context.Background(), store, caller.ID)
	for _, edge := range resolved {
		if edge.Kind != basetypes.EdgeCalls {
			continue
		}
		node := graph_testutil.Node(t, context.Background(), store, edge.To)
		if node != nil && node.QualName == "database/sql.DB.QueryContext" {
			return
		}
	}
	t.Fatal("expected database/sql.DB.QueryContext target")
}
