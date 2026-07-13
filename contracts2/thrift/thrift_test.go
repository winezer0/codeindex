package thrift_test

import (
	"testing"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/parser/memstore"
	"github.com/winezer0/codeindex/contracts2/thrift"
)

// TestThriftExtractor_Provider 验证 Thrift 服务定义提取。
func TestThriftExtractor_Provider(t *testing.T) {
	src := []byte(`namespace go calculator
service Calculator {
	i32 add(1:i32 a, 2:i32 b)
	string echo(1:string msg)
}
`)
	ext := &thrift.ThriftExtractor{}
	got := ext.Extract("calculator.thrift", src, store)

	if len(got) != 2 {
		t.Fatalf("expected 2 contracts, got %d; details: %+v", len(got), got)
	}

	methods := map[string]string{}
	for _, c := range got {
		if m, ok := c.Meta["method"].(string); ok {
			methods[m] = c.ID
		}
	}
	if _, ok := methods["add"]; !ok {
		t.Errorf("method 'add' not found; got: %+v", methods)
	}
	if _, ok := methods["echo"]; !ok {
		t.Errorf("method 'echo' not found; got: %+v", methods)
	}

	// 验证所有契约都是 provider
	for _, c := range got {
		if c.Role != contracts2.RoleProvider {
			t.Errorf("role = %v, want provider", c.Role)
		}
		if c.Type != contracts2.ContractThrift {
			t.Errorf("type = %v, want thrift", c.Type)
		}
	}
}

// TestThriftExtractor_SupportedLanguages 验证支持的语言。
func TestThriftExtractor_SupportedLanguages(t *testing.T) {
	ext := &thrift.ThriftExtractor{}
	langs := ext.SupportedLanguages()
	if len(langs) < 3 {
		t.Fatalf("expected at least 3 languages, got %d", len(langs))
	}
}

var store = memstore.NewMemoryStore(nil, nil)
