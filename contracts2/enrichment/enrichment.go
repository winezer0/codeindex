// Package enrichment 提供多语言 handler body schema 增强功能。
package enrichment

import (
	"sync"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/codeindex/contracts2/bodyfacts"
	"github.com/winezer0/parser/basetypes"
)

// SchemaHint 表示从 handler body 提取的 schema 提示。
type SchemaHint struct {
	FieldName string
	Type      string
	Source    string // "response_json", "request_binding", "query_param", "status_code"
}

// Enricher 定义语言特定的 schema 增强器接口。
type Enricher interface {
	// Enrich 从源码和 handler 节点中提取 schema hint。
	Enrich(c *contracts2.Contract, src []byte, handlerNode *basetypes.Node) []SchemaHint

	// SupportedFrameworks 返回此增强器支持的框架名称列表。
	SupportedFrameworks() []string
}

var (
	mu        sync.RWMutex
	enrichers = map[string]Enricher{}
)

// RegisterEnricher 注册框架特定的增强器。
func RegisterEnricher(framework string, e Enricher) {
	if framework == "" || e == nil {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	enrichers[framework] = e
}

// getEnricher 按框架名查找已注册的增强器。
func getEnricher(framework string) (Enricher, bool) {
	mu.RLock()
	defer mu.RUnlock()
	e, ok := enrichers[framework]
	return e, ok
}

// EnrichHTTPContract 是增强入口: 根据语言+框架分发到对应 Enricher。
// framework 通过 c.Meta["framework"] 获取，未匹配到注册增强器时直接返回。
func EnrichHTTPContract(c *contracts2.Contract, src []byte, lang string) {
	if c == nil || len(src) == 0 {
		return
	}
	if c.Meta == nil {
		return
	}
	fw, _ := c.Meta["framework"].(string)
	if fw == "" {
		return
	}
	e, ok := getEnricher(fw)
	if !ok {
		return
	}
	hints := e.Enrich(c, src, nil)
	if len(hints) == 0 {
		return
	}
	if c.Meta == nil {
		c.Meta = map[string]any{}
	}
	var hintsAny []map[string]string
	for _, h := range hints {
		hintsAny = append(hintsAny, map[string]string{
			"field_name": h.FieldName,
			"type":       h.Type,
			"source":     h.Source,
		})
	}
	c.Meta["schema_hints"] = hintsAny
}

// EnrichWithBodyFacts 使用 BodyFacts 接口增强(用于 Go tree-sitter 路径)。
func EnrichWithBodyFacts(c *contracts2.Contract, bf bodyfacts.BodyFacts) {
	bodyfacts.EnrichHTTPContract(c, bf)
}

func init() {
	RegisterEnricher("gin", &regexEnricher{framework: "gin", lang: "go"})
	RegisterEnricher("echo", &regexEnricher{framework: "echo", lang: "go"})
	RegisterEnricher("chi", &regexEnricher{framework: "chi", lang: "go"})
	RegisterEnricher("fiber", &regexEnricher{framework: "fiber", lang: "go"})
	RegisterEnricher("express", &regexEnricher{framework: "express", lang: "ts"})
	RegisterEnricher("nestjs", &regexEnricher{framework: "nestjs", lang: "ts"})
	RegisterEnricher("fastapi", &regexEnricher{framework: "fastapi", lang: "python"})
	RegisterEnricher("flask", &regexEnricher{framework: "flask", lang: "python"})
	RegisterEnricher("spring", &regexEnricher{framework: "spring", lang: "java"})
}
