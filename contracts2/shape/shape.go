// Package shape 提供请求/响应体结构提取功能。
package shape

import (
	"encoding/json"

	"github.com/winezer0/codeindex/contracts2"
)

// ExtractShape 从 JSON 示例中提取结构信息。
func ExtractShape(data []byte) (map[string]interface{}, error) {
	var result map[string]interface{}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, err
	}
	return result, nil
}

// InferType 从值推断类型名称。
func InferType(v interface{}) string {
	switch val := v.(type) {
	case string:
		return "string"
	case float64:
		if val == float64(int64(val)) {
			return "int"
		}
		return "float64"
	case bool:
		return "bool"
	case nil:
		return "null"
	case []interface{}:
		return "array"
	case map[string]interface{}:
		return "object"
	default:
		return "unknown"
	}
}

// EnrichShapeMeta 将 shape 信息写入学契约 Meta。
func EnrichShapeMeta(c *contracts2.Contract, shape map[string]interface{}) {
	if c == nil || len(shape) == 0 {
		return
	}
	if c.Meta == nil {
		c.Meta = map[string]any{}
	}
	c.Meta["shape"] = shape
	c.Meta["schema_source"] = "extracted"
}
