// Package cfgscan provides third-party package dependency contract extraction.
package cfgscan

import (
	"context"
	"strings"

	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

// GoModExtractor detects require directives in go.mod.
type GoModExtractor struct {
	// TrackedRepos maps tracked repository names to module paths.
	TrackedRepos map[string]string
}

func (e *GoModExtractor) SupportedLanguages() []string { return []string{"go"} }

func (e *GoModExtractor) Extract(ctx context.Context, filePath string, src []byte, store memstore.ContextStore) []contractmodel.Contract {
	if !strings.HasSuffix(filePath, "go.mod") {
		return nil
	}

	var out []contractmodel.Contract
	lines := strings.Split(string(src), "\n")
	inRequireBlock := false

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "//") {
			continue
		}

		// Track require blocks.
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
			contractID := contractmodel.MakeContractID(contractmodel.ContractDependency, shortName, "", "", modulePath)
			out = append(out, contractmodel.Contract{
				ID: contractID, Type: contractmodel.ContractDependency, Role: contractmodel.RoleConsumer,
				FilePath: filePath, Meta: map[string]any{basetypes.MetaModule: modulePath, basetypes.MetaVersion: version},
				Origin:      basetypes.OriginTextMatched,
			})
		}
	}

	return out
}
