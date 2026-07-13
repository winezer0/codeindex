// Package di 提供 NestJS 风格依赖注入绑定契约提取功能。
package di

import (
	"regexp"
	"strings"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/parser/memstore"
)

// DIExtractor 检测 NestJS 风格的依赖注入绑定模式。
type DIExtractor struct{}

var _ contracts2.Extractor = (*DIExtractor)(nil)

// SupportedLanguages 返回支持的语言列表。
func (e *DIExtractor) SupportedLanguages() []string {
	return []string{"typescript", "javascript"}
}

// Extract 扫描源码中的 DI 模式并返回契约。
func (e *DIExtractor) Extract(filePath string, src []byte, store memstore.Store) []contracts2.Contract {
	lang := contracts2.DetectLanguage(filePath)
	if lang != "typescript" && lang != "javascript" {
		return nil
	}

	var out []contracts2.Contract
	text := string(src)
	lines := strings.Split(text, "\n")

	// NestJS @Module providers 模式
	providerRe := regexp.MustCompile(`provide\s*:\s*['"](\w+)['"]`)
	for _, m := range providerRe.FindAllStringSubmatchIndex(text, -1) {
		token := text[m[2]:m[3]]
		lineNum := contracts2.LineAtOffset(lines, m[0])

		contractID := contracts2.MakeContractID(contracts2.ContractDI, token, "", "", "")
		out = append(out, contracts2.Contract{
			ID:        contractID,
			Type:      contracts2.ContractDI,
			Role:      contracts2.RoleProvider,
			FilePath:  filePath,
			Line:      lineNum,
			Meta:      map[string]any{"token": token},
			Confidence: 0.9,
		})
	}

	// NestJS @Inject 消费方模式
	injectRe := regexp.MustCompile(`@Inject\(\s*['"](\w+)['"]\s*\)`)
	for _, m := range injectRe.FindAllStringSubmatchIndex(text, -1) {
		token := text[m[2]:m[3]]
		lineNum := contracts2.LineAtOffset(lines, m[0])

		contractID := contracts2.MakeContractID(contracts2.ContractDI, token, "", "", "")
		out = append(out, contracts2.Contract{
			ID:        contractID,
			Type:      contracts2.ContractDI,
			Role:      contracts2.RoleConsumer,
			FilePath:  filePath,
			Line:      lineNum,
			Meta:      map[string]any{"token": token},
			Confidence: 0.85,
		})
	}

	// NestJS 微服务 @MessagePattern 模式
	msgPatternRe := regexp.MustCompile(`@MessagePattern\s*\(\s*['"]([^'"]+)['"]\s*\)`)
	for _, m := range msgPatternRe.FindAllStringSubmatchIndex(text, -1) {
		pattern := text[m[2]:m[3]]
		lineNum := contracts2.LineAtOffset(lines, m[0])

		contractID := contracts2.MakeContractID(contracts2.ContractDI, pattern, "", "", "")
		out = append(out, contracts2.Contract{
			ID:        contractID,
			Type:      contracts2.ContractDI,
			Role:      contracts2.RoleProvider,
			FilePath:  filePath,
			Line:      lineNum,
			Meta:      map[string]any{"pattern": pattern, "kind": "message"},
			Confidence: 0.9,
		})
	}

	// NestJS 微服务 @EventPattern 模式
	eventPatternRe := regexp.MustCompile(`@EventPattern\s*\(\s*['"]([^'"]+)['"]\s*\)`)
	for _, m := range eventPatternRe.FindAllStringSubmatchIndex(text, -1) {
		pattern := text[m[2]:m[3]]
		lineNum := contracts2.LineAtOffset(lines, m[0])

		contractID := contracts2.MakeContractID(contracts2.ContractDI, pattern, "", "", "")
		out = append(out, contracts2.Contract{
			ID:        contractID,
			Type:      contracts2.ContractDI,
			Role:      contracts2.RoleProvider,
			FilePath:  filePath,
			Line:      lineNum,
			Meta:      map[string]any{"pattern": pattern, "kind": "event"},
			Confidence: 0.9,
		})
	}

	return out
}




func init() {
	contracts2.RegisterExtractor(&DIExtractor{})
}
