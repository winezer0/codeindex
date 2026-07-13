package shape_test

import (
	"testing"

	"github.com/winezer0/codeindex/contracts2/shape"
)

func TestJavaShapeExtractor_SupportedLanguages(t *testing.T) {
	ext := &shape.JavaShapeExtractor{}
	langs := ext.SupportedLanguages()
	if len(langs) != 1 || langs[0] != "java" {
		t.Fatalf("expected [java], got %v", langs)
	}
}

func TestJavaShapeExtractor_BasicClass(t *testing.T) {
	src := []byte(`public class User {
    private int id;
    private String name;
    private String email;
}
`)
	ext := &shape.JavaShapeExtractor{}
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
	if fields[1].Name != "name" || fields[1].Type != "String" {
		t.Errorf("field[1] mismatch: %+v", fields[1])
	}
}

func TestJavaShapeExtractor_Repeated(t *testing.T) {
	src := []byte(`public class Profile {
    private List<String> tags;
    private String bio;
}
`)
	ext := &shape.JavaShapeExtractor{}
	fields, err := ext.ExtractFields(src, "Profile")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(fields) != 2 {
		t.Fatalf("expected 2 fields, got %d: %+v", len(fields), fields)
	}
	if !fields[0].Repeated {
		t.Errorf("expected tags to be repeated: %+v", fields[0])
	}
	if fields[1].Name != "bio" || fields[1].Type != "String" {
		t.Errorf("field[1] mismatch: %+v", fields[1])
	}
}

func TestJavaShapeExtractor_JsonProperty(t *testing.T) {
	src := []byte(`public class Config {
    @JsonProperty("server_port")
    private int port;
    private String host;
}
`)
	ext := &shape.JavaShapeExtractor{}
	fields, err := ext.ExtractFields(src, "Config")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(fields) != 2 {
		t.Fatalf("expected 2 fields, got %d", len(fields))
	}
	if fields[0].JSONTag != "server_port" {
		t.Errorf("expected JSONTag 'server_port', got '%s'", fields[0].JSONTag)
	}
}

func TestJavaShapeExtractor_NotFound(t *testing.T) {
	src := []byte(`public class User {
    private int id;
}
`)
	ext := &shape.JavaShapeExtractor{}
	_, err := ext.ExtractFields(src, "NonExistent")
	if err == nil {
		t.Fatal("expected error for non-existent class")
	}
}
