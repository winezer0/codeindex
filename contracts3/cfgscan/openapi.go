// Package openapi 提供 OpenAPI 规范契约提取功能。
package cfgscan

import (
	"encoding/json"
	"regexp"
	"strings"

	"github.com/winezer0/codeindex/contracts3"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

// OpenAPIExtractor 检测 OpenAPI/Swagger 规范定义的接口。
type OpenAPIExtractor struct{}

var _ contracts3.Extractor = (*OpenAPIExtractor)(nil)

// SupportedLanguages 返回支持的语言列表。
func (e *OpenAPIExtractor) SupportedLanguages() []string {
	return []string{"yaml", "json"}
}

// Extract 从 OpenAPI 规范文件中提取契约（支持 JSON 和 YAML）。
func (e *OpenAPIExtractor) Extract(filePath string, src []byte, store memstore.Store) []contracts3.Contract {
	ext := strings.ToLower(filePath)
	if !strings.HasSuffix(ext, ".yaml") && !strings.HasSuffix(ext, ".yml") && !strings.HasSuffix(ext, ".json") {
		return nil
	}

	if strings.HasSuffix(ext, ".yaml") || strings.HasSuffix(ext, ".yml") {
		return e.extractYAML(src, filePath)
	}

	return e.extractJSON(src, filePath)
}

// extractJSON 浠?JSON 鏍煎紡鐨?OpenAPI 瑙勮寖涓彁鍙栧绾︺€?
func (e *OpenAPIExtractor) extractJSON(src []byte, filePath string) []contracts3.Contract {
	var spec map[string]interface{}
	if err := json.Unmarshal(src, &spec); err != nil {
		return nil
	}

	paths, ok := spec["paths"].(map[string]interface{})
	if !ok {
		return nil
	}

	var out []contracts3.Contract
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
				normPath := contracts3.NormalizeHTTPPath(path)
				contractID, canonicalPath, paramNames := contracts3.MakeHTTPContractID(method, path)
				_ = normPath
				_ = paramNames

				out = append(out, contracts3.Contract{
					ID:         contractID,
					Type:       contracts3.ContractOpenAPI,
					Role:       contracts3.RoleProvider,
					FilePath:   filePath,
					Meta:       map[string]any{basetypes.MetaPath: canonicalPath, basetypes.MetaOperationID: operationID},
					Confidence: 0.95,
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

// extractYAML 从 YAML 格式的 OpenAPI 规范中提取契约（正则解析，无外部依赖）。
func (e *OpenAPIExtractor) extractYAML(src []byte, filePath string) []contracts3.Contract {
	text := string(src)
	var out []contracts3.Contract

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
			normPath := contracts3.NormalizeHTTPPath(pe.path)

			operationID := ""
			if idIdx < len(opIDMatches) {
				idMatch := opIDMatches[idIdx]
				operationID = text[idMatch[2]:idMatch[3]]
				idIdx++
			}
			if operationID == "" {
				operationID = method + "_" + strings.ReplaceAll(pe.path, "/", "_")
			}

			contractID, canonicalPath, paramNames := contracts3.MakeHTTPContractID(method, pe.path)
			_, _ = canonicalPath, paramNames
			out = append(out, contracts3.Contract{
				ID:         contractID,
				Type:       contracts3.ContractOpenAPI,
				Role:       contracts3.RoleProvider,
				FilePath:   filePath,
				Meta:       map[string]any{basetypes.MetaPath: normPath, basetypes.MetaOperationID: operationID},
				Confidence: 0.9,
			})
			opIdx++
		}
	}

	return out
}

var openapiPathParamRe = regexp.MustCompile(`\{([^}]+)\}`)

// extractPathParams 从路径中提取参数名。
func extractPathParams(path string) []string {
	matches := openapiPathParamRe.FindAllStringSubmatch(path, -1)
	var params []string
	for _, m := range matches {
		params = append(params, m[1])
	}
	return params
}

func init() {
	contracts3.RegisterExtractor(&OpenAPIExtractor{})
}
