package shape_test

import (
	"testing"

	"github.com/winezer0/codeindex/contracts2/shape"
)

func TestPyShapeExtractor_SupportedLanguages(t *testing.T) {
	ext := &shape.PyShapeExtractor{}
	langs := ext.SupportedLanguages()
	if len(langs) != 1 || langs[0] != "python" {
		t.Fatalf("expected [python], got %v", langs)
	}
}

func TestPyShapeExtractor_DataclassBasic(t *testing.T) {
	src := []byte(`from dataclasses import dataclass

@dataclass
class User:
    id: int
    name: str
    email: str
`)
	ext := &shape.PyShapeExtractor{}
	fields, err := ext.ExtractFields(src, "User")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(fields) != 3 {
		t.Fatalf("expected 3 fields, got %d: %+v", len(fields), fields)
	}
	if fields[0].Name != "id" || fields[0].Type != "int" {
		t.Errorf("field[0] mismatch: %+v", fields[0])
	}
}

func TestPyShapeExtractor_PydanticOptional(t *testing.T) {
	src := []byte(`from pydantic import BaseModel
from typing import Optional, List

class Profile(BaseModel):
    nickname: Optional[str]
    tags: List[str]
    age: int
`)
	ext := &shape.PyShapeExtractor{}
	fields, err := ext.ExtractFields(src, "Profile")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(fields) != 3 {
		t.Fatalf("expected 3 fields, got %d: %+v", len(fields), fields)
	}
	// Optional[str] not required
	if fields[0].Required {
		t.Errorf("expected nickname to be optional: %+v", fields[0])
	}
	// List[str] repeated
	if !fields[1].Repeated {
		t.Errorf("expected tags to be repeated: %+v", fields[1])
	}
	// age: int required
	if !fields[2].Required {
		t.Errorf("expected age to be required: %+v", fields[2])
	}
}

func TestPyShapeExtractor_NoDecorator(t *testing.T) {
	src := []byte(`class Plain:
    x: int
`)
	ext := &shape.PyShapeExtractor{}
	_, err := ext.ExtractFields(src, "Plain")
	if err == nil {
		t.Fatal("expected error for class without dataclass/BaseModel")
	}
}

func TestPyShapeExtractor_NotFound(t *testing.T) {
	src := []byte(`from dataclasses import dataclass

@dataclass
class User:
    id: int
`)
	ext := &shape.PyShapeExtractor{}
	_, err := ext.ExtractFields(src, "NonExistent")
	if err == nil {
		t.Fatal("expected error for non-existent class")
	}
}
