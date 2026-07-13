package gomod_test

import (
	"testing"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/parser/memstore"
	"github.com/winezer0/codeindex/contracts2/gomod"
)

// TestGoModExtractor_Dependencies 验证 go.mod 依赖检测。
func TestGoModExtractor_Dependencies(t *testing.T) {
	src := []byte(`module example.com/myapp

go 1.21

require (
	github.com/foo/bar v1.2.0
	github.com/baz/qux v0.5.0
)
`)
	ext := &gomod.GoModExtractor{}
	contracts := ext.Extract("go.mod", src, store)

	if len(contracts) != 2 {
		t.Fatalf("expected 2 contracts, got %d; details: %+v", len(contracts), contracts)
	}

	modules := map[string]string{}
	for _, c := range contracts {
		if c.Role == contracts2.RoleConsumer {
			if m, ok := c.Meta["module"].(string); ok {
				modules[m] = c.ID
			}
		}
	}
	if _, ok := modules["github.com/foo/bar"]; !ok {
		t.Errorf("github.com/foo/bar not found; got: %+v", modules)
	}
	if _, ok := modules["github.com/baz/qux"]; !ok {
		t.Errorf("github.com/baz/qux not found; got: %+v", modules)
	}

	// 验证所有契约都是 dependency 类型
	for _, c := range contracts {
		if c.Type != contracts2.ContractDependency {
			t.Errorf("type = %v, want dependency", c.Type)
		}
	}
}

// TestGoModExtractor_NonGoMod 验证非 go.mod 文件返回 nil。
func TestGoModExtractor_NonGoMod(t *testing.T) {
	src := []byte(`package main`)
	ext := &gomod.GoModExtractor{}
	got := ext.Extract("main.go", src, store)
	if got != nil {
		t.Errorf("expected nil for non-go.mod, got: %+v", got)
	}
}

// TestGoModExtractor_SupportedLanguages 验证支持的语言。
func TestGoModExtractor_SupportedLanguages(t *testing.T) {
	ext := &gomod.GoModExtractor{}
	langs := ext.SupportedLanguages()
	if len(langs) != 1 || langs[0] != "go" {
		t.Errorf("expected [go], got %v", langs)
	}
}

var store = memstore.NewMemoryStore(nil, nil)
