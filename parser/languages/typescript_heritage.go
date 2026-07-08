package languages

import (
	"strings"

	"github.com/winezer0/codeindex/parser/basetypes"
	sitter "github.com/winezer0/codeindex/parser/tsitter"
)

func emitTSClassHeritage(classNode *sitter.Node, src []byte, filePath, classID string, result *basetypes.ExtractionResult) {
	if classNode == nil {
		return
	}
	for i := 0; i < int(classNode.NamedChildCount()); i++ {
		child := classNode.NamedChild(i)
		if child == nil {
			continue
		}
		switch child.Type() {
		case "class_heritage", "extends_type_clause", "implements_type_clause":
			emitTSHeritageClause(child, src, filePath, classID, result)
		}
	}
}

func emitTSInterfaceHeritage(interfaceNode *sitter.Node, src []byte, filePath, interfaceID string, result *basetypes.ExtractionResult) {
	if interfaceNode == nil {
		return
	}
	for i := 0; i < int(interfaceNode.NamedChildCount()); i++ {
		child := interfaceNode.NamedChild(i)
		if child == nil {
			continue
		}
		if child.Type() != "extends_type_clause" {
			continue
		}
		emitTSClauseTargets(child.Content(src), basetypes.EdgeExtends, filePath, interfaceID, int(child.StartPoint().Row)+1, result)
	}
}

func emitTSHeritageClause(heritage *sitter.Node, src []byte, filePath, fromID string, result *basetypes.ExtractionResult) {
	if heritage == nil {
		return
	}
	text := strings.TrimSpace(heritage.Content(src))
	if text == "" {
		return
	}
	line := int(heritage.StartPoint().Row) + 1

	if idx := strings.Index(text, " implements "); idx >= 0 {
		emitTSClauseTargets(text[:idx], basetypes.EdgeExtends, filePath, fromID, line, result)
		emitTSClauseTargets(text[idx+1:], basetypes.EdgeImplements, filePath, fromID, line, result)
		return
	}

	kind := basetypes.EdgeExtends
	if strings.HasPrefix(text, "implements ") || heritage.Type() == "implements_type_clause" {
		kind = basetypes.EdgeImplements
	}
	emitTSClauseTargets(text, kind, filePath, fromID, line, result)
}

func emitTSClauseTargets(clause string, kind basetypes.EdgeKind, filePath, fromID string, line int, result *basetypes.ExtractionResult) {
	clause = strings.TrimSpace(clause)
	clause = strings.TrimPrefix(clause, "extends ")
	clause = strings.TrimPrefix(clause, "implements ")
	for _, part := range strings.Split(clause, ",") {
		name := tsHeritageTargetNameFromText(part)
		if name == "" {
			continue
		}
		to := filePath + "::" + name
		if !isTSNodeDefined(result, to) {
			to = "unresolved::" + name
		}
		result.Edges = append(result.Edges, &basetypes.Edge{
			From:     fromID,
			To:       to,
			Kind:     kind,
			FilePath: filePath,
			Line:     line,
		})
	}
}

func tsHeritageTargetNameFromText(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if idx := strings.Index(raw, "<"); idx >= 0 {
		raw = raw[:idx]
	}
	if idx := strings.LastIndex(raw, "."); idx >= 0 {
		raw = raw[idx+1:]
	}
	return strings.TrimSpace(raw)
}

func isTSNodeDefined(result *basetypes.ExtractionResult, nodeID string) bool {
	for _, node := range result.Nodes {
		if node.ID == nodeID {
			return true
		}
	}
	return false
}
