// Package di 提供 NestJS 风格依赖注入绑定契约提取功能。
package di

import (
	"regexp"
	"strings"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/parser/basetypes"
)

// DIExtractor 检测 NestJS 风格的依赖注入绑定模式。
type DIExtractor struct{}

var _ contracts2.Extractor = (*DIExtractor)(nil)

// SupportedLanguages 返回支持的语言列表。
func (e *DIExtractor) SupportedLanguages() []string {
	return []string{"typescript", "javascript"}
}

// Extract 扫描源码中的 DI 模式并返回契约。
func (e *DIExtractor) Extract(filePath string, src []byte, nodes []*basetypes.Node, edges []*basetypes.Edge) []contracts2.Contract {
	lang := detectLanguage(filePath)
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
		lineNum := lineAtOffset(lines, m[0])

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
		lineNum := lineAtOffset(lines, m[0])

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

	return out
}

func detectLanguage(filePath string) string {
	switch {
	case strings.HasSuffix(filePath, ".ts"), strings.HasSuffix(filePath, ".tsx"):
		return "typescript"
	case strings.HasSuffix(filePath, ".js"), strings.HasSuffix(filePath, ".jsx"):
		return "javascript"
	}
	return ""
}

func lineAtOffset(lines []string, offset int) int {
	pos := 0
	for i, l := range lines {
		pos := pos + len(l) + 1
		if pos > offset {
			return i + 1
		}
	}
	return len(lines)
}

// Ensure regexp is used
var _ = regexp.MustCompile
