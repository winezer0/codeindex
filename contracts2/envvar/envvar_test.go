package envvar_test

import (
	"testing"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/parser/memstore"
	"github.com/winezer0/codeindex/contracts2/envvar"
)

// TestEnvVarExtractor_Go 验证 Go 环境变量检测。
func TestEnvVarExtractor_Go(t *testing.T) {
	src := []byte(`package main
import "os"
func load() {
	host := os.Getenv("DB_HOST")
	port := os.Getenv("DB_PORT")
}
`)
	ext := &envvar.EnvVarExtractor{}
	got := ext.Extract("config.go", src, store)

	if len(got) != 2 {
		t.Fatalf("expected 2 contracts, got %d; details: %+v", len(got), got)
	}

	vars := map[string]bool{}
	for _, c := range got {
		if c.Role == contracts2.RoleConsumer {
			if v, ok := c.Meta["variable"].(string); ok {
				vars[v] = true
			}
		}
	}
	if !vars["DB_HOST"] {
		t.Errorf("DB_HOST not found; got: %+v", vars)
	}
	if !vars["DB_PORT"] {
		t.Errorf("DB_PORT not found; got: %+v", vars)
	}
}

// TestEnvVarExtractor_Python 验证 Python 环境变量检测。
func TestEnvVarExtractor_Python(t *testing.T) {
	src := []byte(`import os
host = os.environ["DB_HOST"]
port = os.getenv("DB_PORT", "5432")
`)
	ext := &envvar.EnvVarExtractor{}
	got := ext.Extract("config.py", src, store)

	if len(got) < 2 {
		t.Fatalf("expected at least 2 contracts, got %d; details: %+v", len(got), got)
	}
}

// TestEnvVarExtractor_TS 验证 TypeScript 环境变量检测。
func TestEnvVarExtractor_TS(t *testing.T) {
	src := []byte(`const host = process.env.DB_HOST;
const port = process.env.DB_PORT;
`)
	ext := &envvar.EnvVarExtractor{}
	got := ext.Extract("config.ts", src, store)

	if len(got) != 2 {
		t.Fatalf("expected 2 contracts, got %d; details: %+v", len(got), got)
	}
}

// TestEnvVarExtractor_SupportedLanguages 验证支持的语言。
func TestEnvVarExtractor_SupportedLanguages(t *testing.T) {
	ext := &envvar.EnvVarExtractor{}
	langs := ext.SupportedLanguages()
	if len(langs) < 5 {
		t.Fatalf("expected at least 5 languages, got %d", len(langs))
	}
}

var store = memstore.NewMemoryStore(nil, nil)
