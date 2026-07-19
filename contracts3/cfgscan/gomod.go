// Package gomod 提供第三方代码包依赖契约提取功能。
package cfgscan

import (
	"strings"

	"github.com/winezer0/codeindex/contracts3"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

// GoModExtractor 检测 go.mod 中的 require 指令。
type GoModExtractor struct {
	// TrackedRepos 跟踪的仓库名称 → 模块路径映射。
	TrackedRepos map[string]string
}

var _ contracts3.Extractor = (*GoModExtractor)(nil)

func (e *GoModExtractor) SupportedLanguages() []string { return []string{"go"} }

func (e *GoModExtractor) Extract(filePath string, src []byte, store memstore.Store) []contracts3.Contract {
	if !strings.HasSuffix(filePath, "go.mod") {
		return nil
	}

	var out []contracts3.Contract
	lines := strings.Split(string(src), "\n")
	inRequireBlock := false

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "//") {
			continue
		}

		// 跟踪 require 块?
		if strings.HasPrefix(trimmed, "require (") || strings.HasPrefix(trimmed, "require(") {
			inRequireBlock = true
			continue
		}
		if inRequireBlock && trimmed == ")" {
			inRequireBlock = false
			continue
		}

		var modulePath, version string
		if strings.HasPrefix(trimmed, "require ") && !strings.HasPrefix(trimmed, "require(") {
			parts := strings.Fields(trimmed)
			if len(parts) >= 3 {
				modulePath = parts[1]
				version = parts[2]
			}
		} else if inRequireBlock {
			parts := strings.Fields(trimmed)
			if len(parts) >= 2 && !strings.HasPrefix(parts[0], ")") {
				modulePath = parts[0]
				version = parts[1]
			}
		}

		if modulePath != "" {
			shortName := modulePath
			if idx := strings.LastIndex(modulePath, "/"); idx >= 0 {
				shortName = modulePath[idx+1:]
			}
			contractID := contracts3.MakeContractID(contracts3.ContractDependency, shortName, "", "", modulePath)
			out = append(out, contracts3.Contract{
				ID: contractID, Type: contracts3.ContractDependency, Role: contracts3.RoleConsumer,
				FilePath: filePath, Meta: map[string]any{basetypes.MetaModule: modulePath, basetypes.MetaVersion: version},
				Confidence: 1.0,
			})
		}
	}

	return out
}

func init() {
	contracts3.RegisterExtractor(&GoModExtractor{})
}
