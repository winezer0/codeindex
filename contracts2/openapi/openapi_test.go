package openapi_test

import (
	"testing"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/parser/memstore"
	"github.com/winezer0/codeindex/contracts2/openapi"
)

// TestOpenAPIExtractor_JsonSpec 验证 OpenAPI JSON 规范提取。
func TestOpenAPIExtractor_JsonSpec(t *testing.T) {
	src := []byte(`{
	"openapi": "3.0.0",
	"paths": {
		"/users": {
			"get": {"operationId": "listUsers"},
			"post": {"operationId": "createUser"}
		}
	}
}`)
	ext := &openapi.OpenAPIExtractor{}
	got := ext.Extract("openapi.json", src, store)

	if len(got) != 2 {
		t.Fatalf("expected 2 contracts, got %d; details: %+v", len(got), got)
	}

	ops := map[string]string{}
	for _, c := range got {
		if op, ok := c.Meta["operationId"].(string); ok {
			ops[op] = c.ID
		}
	}
	if _, ok := ops["listUsers"]; !ok {
		t.Errorf("listUsers not found; got: %+v", ops)
	}
	if _, ok := ops["createUser"]; !ok {
		t.Errorf("createUser not found; got: %+v", ops)
	}

	// 验证所有契约都是 provider
	for _, c := range got {
		if c.Role != contracts2.RoleProvider {
			t.Errorf("role = %v, want provider", c.Role)
		}
		if c.Type != contracts2.ContractOpenAPI {
			t.Errorf("type = %v, want openapi", c.Type)
		}
	}
}

// TestOpenAPIExtractor_NonOpenAPI 验证非 OpenAPI 文件返回 nil。
func TestOpenAPIExtractor_NonOpenAPI(t *testing.T) {
	src := []byte(`package main`)
	ext := &openapi.OpenAPIExtractor{}
	got := ext.Extract("main.go", src, store)
	if got != nil {
		t.Errorf("expected nil for non-openapi, got: %+v", got)
	}
}

// TestOpenAPIExtractor_SupportedLanguages 验证支持的语言。
func TestOpenAPIExtractor_SupportedLanguages(t *testing.T) {
	ext := &openapi.OpenAPIExtractor{}
	langs := ext.SupportedLanguages()
	if len(langs) < 2 {
		t.Fatalf("expected at least 2 languages, got %d", len(langs))
	}
	// 验证 JSON 支持
	found := false
	for _, l := range langs {
		if l == "json" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("json not found in supported languages: %v", langs)
	}
}

var store = memstore.NewMemoryStore(nil, nil)
