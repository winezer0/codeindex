package shape_test

import (
	"testing"

	"github.com/winezer0/codeindex/contracts2/shape"
)

func TestExtractShapeFromSource_DispatchGo(t *testing.T) {
	src := []byte(`package model
type User struct {
	ID   int    ` + "`json:\"id\"`" + `
	Name string ` + "`json:\"name\"`" + `
}
`)
	fields, err := shape.ExtractShapeFromSource("user.go", src, "User")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(fields) != 2 {
		t.Fatalf("expected 2 fields, got %d", len(fields))
	}
}

func TestExtractShapeFromSource_DispatchTS(t *testing.T) {
	src := []byte(`export interface User {
  id: number;
  name: string;
}`)
	fields, err := shape.ExtractShapeFromSource("user.ts", src, "User")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(fields) != 2 {
		t.Fatalf("expected 2 fields, got %d", len(fields))
	}
}

func TestExtractShapeFromSource_DispatchPython(t *testing.T) {
	src := []byte(`from dataclasses import dataclass

@dataclass
class User:
    id: int
    name: str
`)
	fields, err := shape.ExtractShapeFromSource("user.py", src, "User")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(fields) != 2 {
		t.Fatalf("expected 2 fields, got %d", len(fields))
	}
}

func TestExtractShapeFromSource_DispatchJava(t *testing.T) {
	src := []byte(`public class User {
    private int id;
    private String name;
}
`)
	fields, err := shape.ExtractShapeFromSource("User.java", src, "User")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(fields) != 2 {
		t.Fatalf("expected 2 fields, got %d", len(fields))
	}
}

func TestExtractShapeFromSource_UnsupportedLanguage(t *testing.T) {
	src := []byte(`whatever`)
	_, err := shape.ExtractShapeFromSource("file.rs", src, "Foo")
	if err == nil {
		t.Fatal("expected error for unsupported language")
	}
}

func TestRegisterShapeExtractor(t *testing.T) {
	ext := &shape.GoShapeExtractor{}
	shape.RegisterShapeExtractor("go", ext)
	// Should be dispatched to
	src := []byte(`package m
type Foo struct {
	Bar int
}
`)
	fields, err := shape.ExtractShapeFromSource("foo.go", src, "Foo")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(fields) != 1 {
		t.Fatalf("expected 1 field, got %d", len(fields))
	}
}
