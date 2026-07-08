package languages

import (
	"strings"

	"github.com/winezer0/codeindex/parser/basetypes"
	sitter "github.com/winezer0/codeindex/parser/tsitter"
)

// extractPhpParentClass returns the immediate base class for a PHP
// class_declaration, or "" when the class has no `extends` clause.
// PHP supports single inheritance, so the `base_clause` child holds
// exactly one name. Used by the scope-based static resolver to
// answer `parent::method()` calls.
func extractPhpParentClass(classNode *sitter.Node, src []byte) string {
	if classNode == nil {
		return ""
	}
	for i := 0; i < int(classNode.NamedChildCount()); i++ {
		child := classNode.NamedChild(i)
		if child.Type() != "base_clause" {
			continue
		}
		for j := 0; j < int(child.NamedChildCount()); j++ {
			sub := child.NamedChild(j)
			switch sub.Type() {
			case "name", "qualified_name":
				text := strings.TrimSpace(sub.Content(src))
				if i := strings.LastIndex(text, `\`); i >= 0 {
					text = text[i+1:]
				}
				return text
			}
		}
	}
	return ""
}

// extractPhpImplements extracts implements relationships from class declarations.
// PHP AST structure: class_interface_clause contains `implements` keyword followed by interface names.
func (e *PHPExtractor) extractPhpImplements(
	classNode *sitter.Node, src []byte,
	filePath string, classID string,
	result *basetypes.ExtractionResult,
) {
	if classNode == nil {
		return
	}

	// 查找 class_interface_clause 节点
	for i := 0; i < int(classNode.NamedChildCount()); i++ {
		child := classNode.NamedChild(i)
		if child.Type() != "class_interface_clause" {
			continue
		}

		// 提取所有接口名
		for j := 0; j < int(child.NamedChildCount()); j++ {
			sub := child.NamedChild(j)
			// 跳过 implements 关键字和逗号
			if sub.Type() == "implements" || sub.Type() == "," {
				continue
			}

			// 提取接口名
			if sub.Type() == "name" || sub.Type() == "qualified_name" {
				ifaceName := strings.TrimSpace(sub.Content(src))
				// 提取短名（去掉命名空间前缀）
				if idx := strings.LastIndex(ifaceName, `\`); idx >= 0 {
					ifaceName = ifaceName[idx+1:]
				}

				ifaceID := filePath + "::" + ifaceName
				// 如果接口不在当前文件定义，指向unresolved
				if !isNodeDefined(result, ifaceID) {
					ifaceID = "unresolved::" + ifaceName
				}

				line := int(classNode.StartPoint().Row) + 1
				result.Edges = append(result.Edges, &basetypes.Edge{
					From:     classID,
					To:       ifaceID,
					Kind:     basetypes.EdgeImplements,
					FilePath: filePath,
					Line:     line,
				})
			}
		}
	}
}

// isNodeDefined checks if a node ID is already defined in the extraction result.
func isNodeDefined(result *basetypes.ExtractionResult, nodeID string) bool {
	for _, node := range result.Nodes {
		if node.ID == nodeID {
			return true
		}
	}
	return false
}
