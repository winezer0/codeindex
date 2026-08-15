package graph_sqlite

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/parser/basetypes"
)

func TestOpenReadOnlyUsesNativeReader(t *testing.T) {
	path := filepath.Join(t.TempDir(), "codeindex.sqlite")
	writer, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	writer.AddNode(&basetypes.Node{ID: "n1", Kind: basetypes.KindFunction, Name: "Handler", FilePath: "handler.go"})
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	reader, err := OpenReadOnly(filepath.ToSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	if node := reader.GetNode("n1"); node == nil || node.Name != "Handler" {
		t.Fatalf("read-only node = %#v", node)
	}
}
