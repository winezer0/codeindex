// Package dangerous 提供各语言常见危险函数预设清单。
//
// 危险函数不是独立查询接口，而是用户定义的查询目标集合。本子包提供内置清单，
// 作为方法流/数据流查询的 Seed/Target，方便用户直接调用而无需手工枚举。
//
// 仅依赖父包 audit（用 audit.CallFlowRule 类型），零 graph_store/query 依赖。
package dangerous

import (
	"sort"

	"github.com/winezer0/codeindex/audit"
)

// Category 危险函数类别。
type Category string

const (
	CategoryCommandInjection  Category = "command-injection"
	CategoryPathTraversal     Category = "path-traversal"
	CategorySSRF              Category = "ssrf"
	CategoryDeserialization   Category = "deserialization"
	CategorySQLInjection      Category = "sql-injection"
	CategoryXSS               Category = "xss"
	CategoryCodeExecution     Category = "code-execution"
	CategoryCryptoMisuse      Category = "crypto-misuse"
	CategorySensitiveDataRead Category = "sensitive-data-read"
	CategoryFileRead          Category = "file-read"
	CategoryFileWrite         Category = "file-write"
	CategoryNetworkBind       Category = "network-bind"
	CategoryProcessSpawn      Category = "process-spawn"
	CategoryRedirect          Category = "open-redirect"
)

// DangerousFunc 单个危险函数条目。
type DangerousFunc struct {
	QualName    string   `json:"qual_name"`
	Name        string   `json:"name"`
	Category    Category `json:"category"`
	Language    string   `json:"language"`
	Package     string   `json:"package"`
	Description string   `json:"description"`
	TaintRole   string   `json:"taint_role"`
}

var allCategories = []Category{
	CategoryCommandInjection,
	CategoryPathTraversal,
	CategorySSRF,
	CategoryDeserialization,
	CategorySQLInjection,
	CategoryXSS,
	CategoryCodeExecution,
	CategoryCryptoMisuse,
	CategorySensitiveDataRead,
	CategoryFileRead,
	CategoryFileWrite,
	CategoryNetworkBind,
	CategoryProcessSpawn,
	CategoryRedirect,
}

// registry 按语言索引的全部危险函数，由各语言数据文件的 init() 调用 register 填充。
var registry = map[string][]DangerousFunc{}

// register 注册某语言的危险函数清单，自动回填 Language 字段。
func register(language string, funcs []DangerousFunc) {
	for i := range funcs {
		funcs[i].Language = language
	}
	registry[language] = append(registry[language], funcs...)
}

// List 返回指定语言、指定类别的危险函数清单。category 为空则返回全部类别。
func List(language string, category Category) []DangerousFunc {
	out := make([]DangerousFunc, 0)
	for _, f := range registry[language] {
		if category == "" || f.Category == category {
			out = append(out, f)
		}
	}
	return out
}

// ListAll 返回指定语言的全部危险函数清单。
func ListAll(language string) []DangerousFunc {
	return List(language, "")
}

// Categories 返回所有类别枚举（固定顺序）。
func Categories() []Category {
	return allCategories
}

// Languages 返回所有已注册语言（字典序）。
func Languages() []string {
	out := make([]string, 0, len(registry))
	for lang := range registry {
		out = append(out, lang)
	}
	sort.Strings(out)
	return out
}

// ToCallFlowRules 把危险函数清单批量转为方法流规则。
// direction: "backward"=查谁调用了危险函数；"forward"=查危险函数调用了谁。
//
// 危险函数作为 Seed 端点，同时写入结构化 SeedPackage/SeedSymbol（完整导入路径+符号短名）。
// 适配器据此走 ResolveStub 精确匹配存根（StubRest==package::symbol），
// 避免 Seed 字符串 "os/exec.Command" 被按短名兜底关联到项目内同名函数。
func ToCallFlowRules(funcs []DangerousFunc, direction string, maxDepth int) []audit.CallFlowRule {
	out := make([]audit.CallFlowRule, 0, len(funcs))
	for _, f := range funcs {
		out = append(out, audit.CallFlowRule{
			Name:        string(f.Category) + ":" + f.Name,
			Seed:        f.QualName,
			SeedPackage: f.Package,
			SeedSymbol:  f.Name,
			Direction:   direction,
			MaxDepth:    maxDepth,
		})
	}
	return out
}
