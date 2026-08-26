// Package cfgscan provides OpenAPI specification contract extraction.
package cfgscan

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"

	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

// OpenAPIExtractor detects interfaces defined in OpenAPI/Swagger specifications.
type OpenAPIExtractor struct{}

// SupportedLanguages returns the list of supported languages.
func (e *OpenAPIExtractor) SupportedLanguages() []string {
	return []string{"yaml", "json"}
}

// Extract extracts contracts from OpenAPI specification files (supports JSON and YAML).
func (e *OpenAPIExtractor) Extract(ctx context.Context, filePath string, src []byte, store memstore.ContextStore) []contractmodel.Contract {
	ext := strings.ToLower(filePath)
	if !strings.HasSuffix(ext, ".yaml") && !strings.HasSuffix(ext, ".yml") && !strings.HasSuffix(ext, ".json") {
		return nil
	}

	if strings.HasSuffix(ext, ".yaml") || strings.HasSuffix(ext, ".yml") {
		return e.extractYAML(src, filePath)
	}

	return e.extractJSON(src, filePath)
}

// extractJSON extracts contracts from a JSON format OpenAPI specification.
func (e *OpenAPIExtractor) extractJSON(src []byte, filePath string) []contractmodel.Contract {
	var spec map[string]interface{}
	if err := json.Unmarshal(src, &spec); err != nil {
		return nil
	}

	paths, ok := spec["paths"].(map[string]interface{})
	if !ok {
		return nil
	}

	var out []contractmodel.Contract
	methods := []string{"get", "post", "put", "delete", "patch", "head", "options"}

	for path, pathItem := range paths {
		pathMap, ok := pathItem.(map[string]interface{})
		if !ok {
			continue
		}
		for _, method := range methods {
			if op, ok := pathMap[method].(map[string]interface{}); ok {
				operationID, _ := op["operationId"].(string)
				if operationID == "" {
					operationID = method + "_" + strings.ReplaceAll(path, "/", "_")
				}
				normPath := contractmodel.NormalizeHTTPPath(path)
				contractID, canonicalPath, paramNames := contractmodel.MakeHTTPContractID(method, path)
				_ = normPath
				_ = paramNames

				out = append(out, contractmodel.Contract{
					ID:         contractID,
					Type:       contractmodel.ContractOpenAPI,
					Role:       contractmodel.RoleProvider,
					FilePath:   filePath,
					Meta:       map[string]any{basetypes.MetaPath: canonicalPath, basetypes.MetaOperationID: operationID},
					Origin:      basetypes.OriginTextMatched,
				})
			}
		}
	}

	return out
}

var (
	yamlPathRe        = regexp.MustCompile(`(?m)^(\s+)(/[\w{}/-]+):\s*$`)
	yamlOperationRe   = regexp.MustCompile(`(?m)^(\s+)(get|post|put|delete|patch|head|options):\s*$`)
	yamlOperationIDRe = regexp.MustCompile(`(?m)^\s+operationId:\s*["']?(\w+)["']?`)
)

// extractYAML extracts contracts from YAML format OpenAPI specifications (regex parsing, no external dependencies).
func (e *OpenAPIExtractor) extractYAML(src []byte, filePath string) []contractmodel.Contract {
	text := string(src)
	var out []contractmodel.Contract

	pathMatches := yamlPathRe.FindAllStringSubmatchIndex(text, -1)
	opMatches := yamlOperationRe.FindAllStringSubmatchIndex(text, -1)
	opIDMatches := yamlOperationIDRe.FindAllStringSubmatchIndex(text, -1)

	type pathEntry struct {
		path  string
		depth int
	}
	var paths []pathEntry
	for _, m := range pathMatches {
		indent := text[m[2]:m[3]]
		path := text[m[4]:m[5]]
		paths = append(paths, pathEntry{path: path, depth: len(indent)})
	}

	opIdx := 0
	idIdx := 0
	for _, pe := range paths {
		for opIdx < len(opMatches) {
			m := opMatches[opIdx]
			indent := text[m[2]:m[3]]
			method := text[m[4]:m[5]]
			if len(indent) <= pe.depth {
				break
			}
			normPath := contractmodel.NormalizeHTTPPath(pe.path)

			operationID := ""
			if idIdx < len(opIDMatches) {
				idMatch := opIDMatches[idIdx]
				operationID = text[idMatch[2]:idMatch[3]]
				idIdx++
			}
			if operationID == "" {
				operationID = method + "_" + strings.ReplaceAll(pe.path, "/", "_")
			}

			contractID, canonicalPath, paramNames := contractmodel.MakeHTTPContractID(method, pe.path)
			_, _ = canonicalPath, paramNames
			out = append(out, contractmodel.Contract{
				ID:         contractID,
				Type:       contractmodel.ContractOpenAPI,
				Role:       contractmodel.RoleProvider,
				FilePath:   filePath,
				Meta:       map[string]any{basetypes.MetaPath: normPath, basetypes.MetaOperationID: operationID},
				Origin:      basetypes.OriginTextMatched,
			})
			opIdx++
		}
	}

	return out
}

var openapiPathParamRe = regexp.MustCompile(`\{([^}]+)\}`)

// extractPathParams extracts parameter names from a path.
func extractPathParams(path string) []string {
	matches := openapiPathParamRe.FindAllStringSubmatch(path, -1)
	var params []string
	for _, m := range matches {
		params = append(params, m[1])
	}
	return params
}
