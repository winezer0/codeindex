// Package springconfig 提供 Spring 配置键提取功能。
//
// 解析 @Value 注解、@ConfigurationProperties 和 SpEL 表达式，
// 生成 ContractEnv 类型契约（环境变量/配置依赖）。
package springconfig

import (
	"regexp"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/parser/memstore"
)

// SpringConfigExtractor 检测 Spring 配置引用模式。
type SpringConfigExtractor struct{}

var _ contracts2.Extractor = (*SpringConfigExtractor)(nil)

// @Value("${key:defaultValue}")
var valueAnnoRe = regexp.MustCompile(`@Value\s*\(\s*["']\$\{([^}:]+)(?::([^}]*))?\}["']`)

// @Value("#{spelExpr}")
var spelRe = regexp.MustCompile(`@Value\s*\(\s*["']#\{([^}]+)\}["']`)

// @ConfigurationProperties(prefix = "...")
var configPropRe = regexp.MustCompile(`@ConfigurationProperties\s*\(\s*prefix\s*=\s*["']([^"']+)["']`)

// SupportedLanguages 返回此提取器支持的语言集合。
func (e *SpringConfigExtractor) SupportedLanguages() []string {
	return []string{"java", "kotlin"}
}

// Extract 扫描源码并返回发现的 Spring 配置契约。
func (e *SpringConfigExtractor) Extract(filePath string, src []byte, store memstore.Store) []contracts2.Contract {
	var out []contracts2.Contract
	text := string(src)
	lang := detectLang(filePath)

	for _, m := range valueAnnoRe.FindAllStringSubmatch(text, -1) {
		key := m[1]
		defVal := m[2]
		out = append(out, newContract(key, defVal, "value_annotation", lang, filePath))
	}

	for _, m := range spelRe.FindAllStringSubmatch(text, -1) {
		expr := m[1]
		out = append(out, newContract(expr, "", "spel", lang, filePath))
	}

	for _, m := range configPropRe.FindAllStringSubmatch(text, -1) {
		prefix := m[1]
		out = append(out, newContract(prefix, "", "config_properties", lang, filePath))
	}

	return out
}

// newContract 构建单个 Spring 配置契约。
func newContract(key, defaultVal, pattern, lang, filePath string) contracts2.Contract {
	contractID := contracts2.MakeContractID(contracts2.ContractEnv, key, "GET", "", key)
	return contracts2.Contract{
		ID:        contractID,
		Type:      contracts2.ContractEnv,
		Role:      contracts2.RoleConsumer,
		FilePath:  filePath,
		Meta:      map[string]any{"key": key, "default": defaultVal, "pattern": pattern, "framework": "spring", "language": lang},
		Confidence: 0.9,
	}
}

// detectLang 根据文件扩展名判断语言。
func detectLang(filePath string) string {
	if len(filePath) > 5 && filePath[len(filePath)-5:] == ".java" {
		return "java"
	}
	if len(filePath) > 7 && filePath[len(filePath)-7:] == ".kt" {
		return "kotlin"
	}
	return "java"
}


func init() {
	contracts2.RegisterExtractor(&SpringConfigExtractor{})
}
