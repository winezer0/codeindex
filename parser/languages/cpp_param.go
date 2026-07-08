package languages

import (
	"fmt"
	"strings"

	"github.com/winezer0/codeindex/parser/basetypes"
	sitter "github.com/winezer0/codeindex/parser/tsitter"
)

// extractParameters extracts function/method parameters and creates param nodes + param_of edges.
func (e *CppExtractor) extractParameters(funcNode *sitter.Node, src []byte, filePath, fileID, funcID string, result *basetypes.ExtractionResult) {
	if funcNode == nil {
		return
	}
	// 查找 function_declarator -> parameter_list
	for i := 0; i < int(funcNode.NamedChildCount()); i++ {
		child := funcNode.NamedChild(i)
		if child.Type() == "function_declarator" {
			for j := 0; j < int(child.NamedChildCount()); j++ {
				gc := child.NamedChild(j)
				if gc.Type() == "parameter_list" {
					// 遍历所有参数
					for k := 0; k < int(gc.NamedChildCount()); k++ {
						param := gc.NamedChild(k)
						if param.Type() == "parameter_declaration" {
							paramName := extractCppParamName(param, src)
							paramType := extractCppParamType(param, src)
							paramLine := int(param.StartPoint().Row) + 1

							paramID := funcID + "::param_" + paramName + "_" + fmt.Sprint(paramLine)
							result.Nodes = append(result.Nodes, &basetypes.Node{
								ID: paramID, Kind: basetypes.KindParam,
								Name: paramName, FilePath: filePath,
								StartLine: paramLine, EndLine: paramLine,
								Language: "cpp",
								Meta:     map[string]any{"type": paramType},
							})
							result.Edges = append(result.Edges, &basetypes.Edge{
								From: paramID, To: funcID,
								Kind:     basetypes.EdgeParamOf,
								FilePath: filePath, Line: paramLine,
							})
						}
					}
				}
			}
			break
		}
	}
}

// extractCppParamName extracts the parameter name from a parameter_declaration node.
func extractCppParamName(param *sitter.Node, src []byte) string {
	// 查找 declarator (可能是 identifier, pointer, reference 等)
	for i := 0; i < int(param.NamedChildCount()); i++ {
		child := param.NamedChild(i)
		name := extractCppIdentifierFromDeclarator(child, src)
		if name != "" {
			return name
		}
	}
	return "unnamed"
}

// extractCppParamType 从参数声明节点中提取参数类型。
func extractCppParamType(param *sitter.Node, src []byte) string {
	typeNode := param.ChildByFieldName("type")
	if typeNode != nil {
		return strings.TrimSpace(typeNode.Content(src))
	}
	return "unknown"
}

// extractCppIdentifierFromDeclarator 从各种声明类型中提取标识符
func extractCppIdentifierFromDeclarator(node *sitter.Node, src []byte) string {
	switch node.Type() {
	case "identifier":
		return strings.TrimSpace(node.Content(src))
	case "pointer_declarator", "reference_declarator":
		// 递归查找内部的 identifier
		for i := 0; i < int(node.NamedChildCount()); i++ {
			child := node.NamedChild(i)
			name := extractCppIdentifierFromDeclarator(child, src)
			if name != "" {
				return name
			}
		}
	}
	return ""
}

// isCppInterfaceInterfaceInterface 检查父类是否可能是接口（纯虚类）。
// 启发式判断：类名以 'I' 开头 且包含纯虚方法（= 0）。
func isCppInterface(parentName string, classNode *sitter.Node, src []byte) bool {
	// 简化的启发式判断: 类名以I开头
	if !strings.HasPrefix(parentName, "I") {
		return false
	}
	// 进一步检查: 扫描类体中是否有纯虚函数(= 0)
	// 这里简化处理,只要名字符合就认为是接口
	return true
}
