package shape_test

import (
	"testing"

	"github.com/winezer0/codeindex/contracts2/shape"
)

func TestTSShapeExtractor_SupportedLanguages(t *testing.T) {
	ext := &shape.TSShapeExtractor{}
	langs := ext.SupportedLanguages()
	if len(langs) != 1 || langs[0] != "typescript" {
		t.Fatalf("expected [typescript], got %v", langs)
	}
}

func TestTSShapeExtractor_BasicInterface(t *testing.T) {
	src := []byte(`export interface User {
  id: number;
  name: string;
  email: string;
}`)
	ext := &shape.TSShapeExtractor{}
	fields, err := ext.ExtractFields(src, "User")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(fields) != 3 {
		t.Fatalf("expected 3 fields, got %d: %+v", len(fields), fields)
	}
	if fields[0].Name != "id" || fields[0].Type != "number" || !fields[0].Required {
		t.Errorf("field[0] mismatch: %+v", fields[0])
	}
	if fields[1].Name != "name" || fields[1].Type != "string" {
		t.Errorf("field[1] mismatch: %+v", fields[1])
	}
}

func TestTSShapeExtractor_OptionalAndRepeated(t *testing.T) {
	src := []byte(`export interface Profile {
  nickname?: string;
  tags: string[];
  age: number;
}`)
	ext := &shape.TSShapeExtractor{}
	fields, err := ext.ExtractFields(src, "Profile")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(fields) != 3 {
		t.Fatalf("expected 3 fields, got %d: %+v", len(fields), fields)
	}
	// name? → optional
	if fields[0].Required {
		t.Errorf("expected nickname to be optional: %+v", fields[0])
	}
	// type[] → repeated
	if !fields[1].Repeated {
		t.Errorf("expected tags to be repeated: %+v", fields[1])
	}
}

func TestTSShapeExtractor_WithComment(t *testing.T) {
	src := []byte(`export interface Config {
  /** the port number */
  port: number;
  host: string;
}`)
	ext := &shape.TSShapeExtractor{}
	fields, err := ext.ExtractFields(src, "Config")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(fields) != 2 {
		t.Fatalf("expected 2 fields, got %d", len(fields))
	}
	if fields[0].Comment != "the port number" {
		t.Errorf("expected comment 'the port number', got '%s'", fields[0].Comment)
	}
}

func TestTSShapeExtractor_NotFound(t *testing.T) {
	src := []byte(`export interface User { id: number; }`)
	ext := &shape.TSShapeExtractor{}
	_, err := ext.ExtractFields(src, "NonExistent")
	if err == nil {
		t.Fatal("expected error for non-existent type")
	}
}

func TestTSShapeExtractor_TypeAlias(t *testing.T) {
	src := []byte(`export type Point = {
  x: number;
  y: number;
}`)
	ext := &shape.TSShapeExtractor{}
	fields, err := ext.ExtractFields(src, "Point")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(fields) != 2 {
		t.Fatalf("expected 2 fields, got %d", len(fields))
	}
}
