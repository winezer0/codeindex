package shape_test

import (
	"testing"

	"github.com/winezer0/codeindex/contracts2/shape"
)

func TestGoShapeExtractor_SupportedLanguages(t *testing.T) {
	ext := &shape.GoShapeExtractor{}
	langs := ext.SupportedLanguages()
	if len(langs) != 1 || langs[0] != "go" {
		t.Fatalf("expected [go], got %v", langs)
	}
}

func TestGoShapeExtractor_BasicStruct(t *testing.T) {
	src := []byte(`package model

type User struct {
	ID   int    ` + "`json:\"id\"`" + `
	Name string ` + "`json:\"name\"`" + `
}
`)
	ext := &shape.GoShapeExtractor{}
	fields, err := ext.ExtractFields(src, "User")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(fields) != 2 {
		t.Fatalf("expected 2 fields, got %d: %+v", len(fields), fields)
	}
	if fields[0].Name != "ID" || fields[0].Type != "int" || fields[0].JSONTag != "id" {
		t.Errorf("field[0] mismatch: %+v", fields[0])
	}
	if fields[1].Name != "Name" || fields[1].Type != "string" || fields[1].JSONTag != "name" {
		t.Errorf("field[1] mismatch: %+v", fields[1])
	}
}

func TestGoShapeExtractor_OptionalAndRepeated(t *testing.T) {
	src := []byte(`package model

type Profile struct {
	Avatar  *string  ` + "`json:\"avatar\"`" + `
	Tags    []string ` + "`json:\"tags\"`" + `
	Nick    string   ` + "`json:\"nick,omitempty\"`" + `
}
`)
	ext := &shape.GoShapeExtractor{}
	fields, err := ext.ExtractFields(src, "Profile")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(fields) != 3 {
		t.Fatalf("expected 3 fields, got %d: %+v", len(fields), fields)
	}
	// *string → optional
	if fields[0].Required {
		t.Errorf("expected Avatar to be optional: %+v", fields[0])
	}
	// []string → repeated
	if !fields[1].Repeated {
		t.Errorf("expected Tags to be repeated: %+v", fields[1])
	}
	// omitempty → optional
	if fields[2].Required {
		t.Errorf("expected Nick to be optional (omitempty): %+v", fields[2])
	}
}

func TestGoShapeExtractor_StructNotFound(t *testing.T) {
	src := []byte(`package model

type User struct {
	ID int
}
`)
	ext := &shape.GoShapeExtractor{}
	_, err := ext.ExtractFields(src, "NonExistent")
	if err == nil {
		t.Fatal("expected error for non-existent struct")
	}
}

func TestGoShapeExtractor_NoTags(t *testing.T) {
	src := []byte(`package model

type Config struct {
	Port int
	Name string
}
`)
	ext := &shape.GoShapeExtractor{}
	fields, err := ext.ExtractFields(src, "Config")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(fields) != 2 {
		t.Fatalf("expected 2 fields, got %d", len(fields))
	}
	if fields[0].Name != "Port" || fields[0].Type != "int" {
		t.Errorf("field[0] mismatch: %+v", fields[0])
	}
}
