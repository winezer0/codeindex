package graph_sqlite

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestPromotedColumns_RoundTrip 验证提升的键落入其列中,
// 从 JSON 数据块中剥离, 并以精确类型恢复到 Meta 中 —
// 而非提升的键保留在数据块中。
func TestPromotedColumns_RoundTrip(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "p.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()

	s.AddNode(&basetypes.Node{
		ID: "f.go::F", Kind: basetypes.KindFunction, Name: "F", FilePath: "f.go",
		Meta: map[string]any{
			basetypes.MetaSignature:  "func F()",
			basetypes.MetaVisibility: "public",
			"doc":                    "F docs",
			basetypes.MetaIsExternal: true,
			"complexity":             5, // non-promoted — must stay in the blob
		},
	})

	n := s.GetNode("f.go::F")
	if n == nil {
		t.Fatal("GetNode returned nil")
	}
	assertType[string](t, n.Meta, basetypes.MetaSignature, "func F()")
	assertType[string](t, n.Meta, basetypes.MetaVisibility, "public")
	assertType[string](t, n.Meta, basetypes.MetaDoc, "F docs")
	assertType[bool](t, n.Meta, basetypes.MetaIsExternal, true)
	assertType[int](t, n.Meta, "complexity", 5)

	var sig, vis, doc sql.NullString
	var ext sql.NullBool
	var blob []byte
	row := s.db.QueryRow(`SELECT signature, visibility, doc, is_external, meta FROM nodes WHERE id=?`, "f.go::F")
	if err := row.Scan(&sig, &vis, &doc, &ext, &blob); err != nil {
		t.Fatal(err)
	}
	if !sig.Valid || sig.String != "func F()" {
		t.Errorf("signature column = %+v", sig)
	}
	if !ext.Valid || !ext.Bool {
		t.Errorf("external column = %+v", ext)
	}
	blobStr := string(blob)
	for _, k := range []string{basetypes.MetaSignature, basetypes.MetaVisibility, basetypes.MetaIsExternal} {
		if strings.Contains(blobStr, k) {
			t.Errorf("blob still contains promoted key %q: %s", k, blobStr)
		}
	}
	if !strings.Contains(blobStr, "complexity") {
		t.Errorf("blob missing non-promoted key complexity: %s", blobStr)
	}
}

// TestPromotedColumns_ExternalFalse 保护 NULL 与 false 的区别:
// 存储的 false 必须作为 false 往返, 不能消失。
func TestPromotedColumns_ExternalFalse(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "p.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	s.AddNode(&basetypes.Node{
		ID: "x", Kind: basetypes.KindFunction, Name: "x", FilePath: "x.go",
		Meta: map[string]any{basetypes.MetaIsExternal: false},
	})
	n := s.GetNode("x")
	if n == nil {
		t.Fatal("nil")
	}
	v, ok := n.Meta[basetypes.MetaIsExternal].(bool)
	if !ok || v != false {
		t.Errorf("is_external false: got %v (%T)", n.Meta[basetypes.MetaIsExternal], n.Meta[basetypes.MetaIsExternal])
	}
}

// TestPromotedColumns_Migration 验证 ensureNodeColumns 将提升的列
// 添加到使用升级前模式创建的数据库中。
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
	s.AddNode(&basetypes.Node{
		ID: "m", Kind: basetypes.KindFunction, Name: "m", FilePath: "m.go",
		Meta: map[string]any{"signature": "sig", basetypes.MetaIsExternal: true},
	})
	n := s.GetNode("m")
	if n == nil {
		t.Fatal("nil after migration")
	}
	assertType[string](t, n.Meta, "signature", "sig")
	assertType[bool](t, n.Meta, basetypes.MetaIsExternal, true)
}
