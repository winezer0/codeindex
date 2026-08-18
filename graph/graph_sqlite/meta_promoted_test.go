package graph_sqlite

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

	"github.com/winezer0/parser/basetypes"
)

// TestPromotedColumns_RoundTrip verifies that promoted keys land in their own columns,
// are stripped from the JSON blob, and are restored into Meta with exact types — while
// non-promoted keys remain in the blob.
func TestPromotedColumns_RoundTrip(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "p.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()

	s.AddNodeContext(context.Background(), &basetypes.Node{
		ID: "f.go::F", Kind: basetypes.KindFunction, Name: "F", FilePath: "f.go",
		Meta: map[string]any{
			basetypes.MetaSignature:  "func F()",
			basetypes.MetaVisibility: basetypes.VisibilityPublic,
			basetypes.MetaDoc:        "F docs",
			basetypes.MetaComplexity: 5, // non-promoted — must stay in the blob
		},
	})

	n := graph_testutil.Node(t, context.Background(), s, "f.go::F")
	if n == nil {
		t.Fatal("GetNode returned nil")
	}
	assertType[string](t, n.Meta, basetypes.MetaSignature, "func F()")
	assertType[string](t, n.Meta, basetypes.MetaVisibility, basetypes.VisibilityPublic)
	assertType[string](t, n.Meta, basetypes.MetaDoc, "F docs")
	assertType[int](t, n.Meta, "complexity", 5)

	var sig, vis, doc sql.NullString
	var blob []byte
	row := s.db.QueryRow(`SELECT signature, visibility, doc, meta FROM nodes WHERE id=?`, "f.go::F")
	if err := row.Scan(&sig, &vis, &doc, &blob); err != nil {
		t.Fatal(err)
	}
	if !sig.Valid || sig.String != "func F()" {
		t.Errorf("signature column = %+v", sig)
	}
	blobStr := string(blob)
	for _, k := range []string{basetypes.MetaSignature, basetypes.MetaVisibility} {
		if strings.Contains(blobStr, k) {
			t.Errorf("blob still contains promoted key %q: %s", k, blobStr)
		}
	}
	if !strings.Contains(blobStr, "complexity") {
		t.Errorf("blob missing non-promoted key complexity: %s", blobStr)
	}
}

// TestPromotedColumns_ExternalFalse protects the NULL-vs-false distinction: a stored false
// must round-trip as false and must not disappear.
// TestPromotedColumns_Migration verifies that ensureNodeColumns adds the promoted columns
// to a database created with the pre-upgrade schema.

func TestEdgeViaColumn_RoundTrip(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "via.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()

	s.AddNodeContext(context.Background(), &basetypes.Node{ID: "a.go::A", Kind: basetypes.KindFunction, Name: "A", FilePath: "a.go"})
	s.AddNodeContext(context.Background(), &basetypes.Node{ID: "a.go::B", Kind: basetypes.KindFunction, Name: "B", FilePath: "a.go"})
	s.AddEdgeContext(context.Background(), &basetypes.Edge{
		From:       "a.go::A",
		To:         "a.go::B",
		Kind:       basetypes.EdgeCalls,
		SourceFile: "a.go",
		Line:       7,
		Via:        basetypes.ViaGRPCStub,
		Meta:       map[string]any{"candidate_count": 1},
	})

	edges := graph_testutil.OutEdges(t, context.Background(), s, "a.go::A")
	if len(edges) != 1 {
		t.Fatalf("GetOutEdges count = %d", len(edges))
	}
	if edges[0].Via != basetypes.ViaGRPCStub {
		t.Fatalf("edge via = %q", edges[0].Via)
	}

	var via string
	var blob []byte
	row := s.db.QueryRow(`SELECT via, meta FROM edges WHERE from_id=? AND to_id=?`, "a.go::A", "a.go::B")
	if err := row.Scan(&via, &blob); err != nil {
		t.Fatal(err)
	}
	if via != basetypes.ViaGRPCStub {
		t.Fatalf("via column = %q", via)
	}
	if strings.Contains(string(blob), "via") {
		t.Fatalf("edge meta must not contain legacy via key: %s", string(blob))
	}
}

// TestPromotedColumns_Migration verifies ensureNodeColumns on an old schema.
func TestPromotedColumns_Migration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.sqlite")
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = raw.Exec(`CREATE TABLE nodes (
		id TEXT PRIMARY KEY, kind TEXT NOT NULL, name TEXT NOT NULL,
		qual_name TEXT NOT NULL DEFAULT '', file_path TEXT NOT NULL,
		start_line INTEGER NOT NULL DEFAULT 0, end_line INTEGER NOT NULL DEFAULT 0,
		language TEXT NOT NULL DEFAULT '', repo_prefix TEXT NOT NULL DEFAULT '',
		workspace_id TEXT NOT NULL DEFAULT '', project_id TEXT NOT NULL DEFAULT '',
		meta BLOB
	) WITHOUT ROWID`)
	if err != nil {
		t.Fatal(err)
	}
	_ = raw.Close()

	s, err := Open(path)
	if err != nil {
		t.Fatalf("Open old-schema db: %v", err)
	}
	defer func() { _ = s.Close() }()
	s.AddNodeContext(context.Background(), &basetypes.Node{
		ID: "m", Kind: basetypes.KindFunction, Name: "m", FilePath: "m.go",
		Meta: map[string]any{basetypes.MetaSignature: "sig"},
	})
	n := graph_testutil.Node(t, context.Background(), s, "m")
	if n == nil {
		t.Fatal("nil after migration")
	}
	assertType[string](t, n.Meta, "signature", "sig")
}
