// Package envvar 提供环境变量依赖契约提取功能。
package envvar

import (
	"regexp"
	"strings"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/parser/memstore"
)

// EnvVarExtractor 检测 os.Getenv 等环境变量访问模式。
type EnvVarExtractor struct{}

var _ contracts2.Extractor = (*EnvVarExtractor)(nil)

func (e *EnvVarExtractor) SupportedLanguages() []string {
	return []string{"go", "typescript", "javascript", "python", "java", "rust", "csharp"}
}

func (e *EnvVarExtractor) Extract(filePath string, src []byte, store memstore.Store) []contracts2.Contract {
	var out []contracts2.Contract
	text := string(src)

	// Go: os.Getenv("KEY")
	goRe := regexp.MustCompile(`os\.Getenv\(\s*"([^"]+)"\s*\)`)
	for _, m := range goRe.FindAllStringSubmatchIndex(text, -1) {
		varName := text[m[2]:m[3]]
		contractID := contracts2.MakeContractID(contracts2.ContractEnv, varName, "", "", "")
		out = append(out, contracts2.Contract{
			ID: contractID, Type: contracts2.ContractEnv, Role: contracts2.RoleConsumer,
			FilePath: filePath, Meta: map[string]any{"variable": varName},
			Confidence: 0.95,
		})
	}

	// Python: os.environ["KEY"] or os.getenv("KEY")
	pyRe := regexp.MustCompile(`os\.environ\[\s*['"]([^'"]+)['"]\s*\]|os\.getenv\(\s*['"]([^'"]+)['"]\s*`)
	for _, m := range pyRe.FindAllStringSubmatchIndex(text, -1) {
		varName := ""
		if m[2] >= 0 && m[3] > m[2] {
			varName = text[m[2]:m[3]]
		} else if m[4] >= 0 && m[5] > m[4] {
			varName = text[m[4]:m[5]]
		}
		if varName == "" {
			continue
		}
		contractID := contracts2.MakeContractID(contracts2.ContractEnv, varName, "", "", "")
		out = append(out, contracts2.Contract{
			ID: contractID, Type: contracts2.ContractEnv, Role: contracts2.RoleConsumer,
			FilePath: filePath, Meta: map[string]any{"variable": varName},
			Confidence: 0.9,
		})
	}

	// TS/JS: process.env.KEY
	tsRe := regexp.MustCompile(`process\.env\.(\w+)`)
	for _, m := range tsRe.FindAllStringSubmatchIndex(text, -1) {
		varName := text[m[2]:m[3]]
		contractID := contracts2.MakeContractID(contracts2.ContractEnv, varName, "", "", "")
		out = append(out, contracts2.Contract{
			ID: contractID, Type: contracts2.ContractEnv, Role: contracts2.RoleConsumer,
			FilePath: filePath, Meta: map[string]any{"variable": varName},
			Confidence: 0.85,
		})
	}

	return out
}

// Ensure strings is used
var _ = strings.HasPrefix


func init() {
	contracts2.RegisterExtractor(&EnvVarExtractor{})
}
