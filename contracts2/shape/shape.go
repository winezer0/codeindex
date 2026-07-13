// Package shape 提供多语言复合类型结构提取功能。
package shape

import (
	"encoding/json"

	"github.com/winezer0/codeindex/contracts2"
)

// Shape 表示一个复合类型结构。
type Shape struct {
	Name      string         `json:"name"`
	Type      string         `json:"type,omitempty"`
	Fields    []ShapeField   `json:"fields,omitempty"`
	JSONShape map[string]any `json:"json_shape,omitempty"`
}

// ShapeField 表示结构中的一个字段。
type ShapeField struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	JSONTag  string `json:"json_tag,omitempty"`
	Required bool   `json:"required"`
	Repeated bool   `json:"repeated,omitempty"`
	Comment  string `json:"comment,omitempty"`
}

// ExtractShape 从 JSON 数据中提取 Shape 结构。
func ExtractShape(data []byte) (*Shape, error) {
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}

	shape := &Shape{
		Fields:    []ShapeField{},
		JSONShape: raw,
	}

	if name, ok := raw["name"].(string); ok {
		shape.Name = name
	}
	if typ, ok := raw["type"].(string); ok {
		shape.Type = typ
	}

	if fieldsraw, ok := raw["fields"].([]any); ok {
		for _, f := range fieldsraw {
			fmap, ok := f.(map[string]any)
			if !ok {
				continue
			}
			sf := ShapeField{
				Required: true,
			}
			if n, ok := fmap["name"].(string); ok {
				sf.Name = n
			}
			if t, ok := fmap["type"].(string); ok {
				sf.Type = t
			}
			if tag, ok := fmap["json_tag"].(string); ok {
				sf.JSONTag = tag
			}
			if req, ok := fmap["required"].(bool); ok {
				sf.Required = req
			}
			if rep, ok := fmap["repeated"].(bool); ok {
				sf.Repeated = rep
			}
			if c, ok := fmap["comment"].(string); ok {
				sf.Comment = c
			}
			shape.Fields = append(shape.Fields, sf)
		}
	}

	return shape, nil
}

// InferType 从值推断类型。
func InferType(v any) string {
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
	case []any:
		return "array"
	case map[string]any:
		return "object"
	default:
		return "unknown"
	}
}

// EnrichShapeMeta 将 shape 写入契约 Meta。
func EnrichShapeMeta(c *contracts2.Contract, shape *Shape) {
	if c == nil || shape == nil {
		return
	}
	if c.Meta == nil {
		c.Meta = map[string]any{}
	}
	c.Meta["shape"] = shape
	c.Meta["schema_source"] = "extracted"
}
