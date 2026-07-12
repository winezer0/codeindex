// Package openapi 提供 OpenAPI 规范契约提取功能。
package openapi

import (
	"encoding/json"
	"regexp"
	"strings"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/parser/basetypes"
)

// OpenAPIExtractor 检测 OpenAPI/Swagger 规范定义的接口。
type OpenAPIExtractor struct{}

var _ contracts2.Extractor = (*OpenAPIExtractor)(nil)

// SupportedLanguages 返回支持的语言列表。
func (e *OpenAPIExtractor) SupportedLanguages() []string {
	return []string{"yaml", "json"}
}

// Extract 从 OpenAPI 规范文件中提取契约。
func (e *OpenAPIExtractor) Extract(filePath string, src []byte, nodes []*basetypes.Node, edges []*basetypes.Edge) []contracts2.Contract {
	if !strings.HasSuffix(filePath, ".yaml") && !strings.HasSuffix(filePath, ".yml") && !strings.HasSuffix(filePath, ".json") {
		return nil
	}

	var spec map[string]interface{}
	if err := json.Unmarshal(src, &spec); err != nil {
		// 尝试 YAML（简化处理：仅支持 JSON 格式）
		return nil
	}

	paths, ok := spec["paths"].(map[string]interface{})
	if !ok {
		return nil
	}

	var out []contracts2.Contract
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
				normPath := contracts2.NormalizeHTTPPath(path)
				contractID := contracts2.MakeContractID(contracts2.ContractOpenAPI, method+" "+normPath, method, "", normPath)

				out = append(out, contracts2.Contract{
					ID:        contractID,
					Type:      contracts2.ContractOpenAPI,
					Role:      contracts2.RoleProvider,
					FilePath:  filePath,
					Meta:      map[string]any{"path": normPath, "operationId": operationID},
					Confidence: 0.95,
				})
			}
		}
	}

	return out
}

// extractPathParams 从路径中提取参数名。
func extractPathParams(path string) []string {
	re := regexp.MustCompile(`\{([^}]+)\}`)
	matches := re.FindAllStringSubmatch(path, -1)
	var params []string
	for _, m := range matches {
		params = append(params, m[1])
	}
	return params
}
