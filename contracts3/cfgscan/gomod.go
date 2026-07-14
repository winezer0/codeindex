// Package gomod 鎻愪緵绗笁鏂逛唬鐮佸寘渚濊禆濂戠害鎻愬彇鍔熻兘銆?
package cfgscan

import (
	"strings"

	"github.com/winezer0/codeindex/contracts3"
	"github.com/winezer0/parser/memstore"
)

// GoModExtractor 妫€娴?go.mod 涓殑 require 鎸囦护銆?
type GoModExtractor struct {
	// TrackedRepos 璺熻釜鐨勪粨搴撳悕绉?鈫?妯″潡璺緞鏄犲皠銆?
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

		// 璺熻釜 require 鍧?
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
				FilePath: filePath, Meta: map[string]any{"module": modulePath, "version": version},
				Confidence: 1.0,
			})
		}
	}

	return out
}


func init() {
	contracts3.RegisterExtractor(&GoModExtractor{})
}