package languages

import (
	"github.com/winezer0/codeindex/parser/basetypes"
	"github.com/winezer0/codeindex/parser/prequery"
	sitter "github.com/winezer0/codeindex/parser/tsitter"
)

func emitJSObjectArrowBodyEdges(fromID, filePath string, arrow *sitter.Node, src []byte, result *basetypes.ExtractionResult) {
	if arrow == nil || result == nil || fromID == "" {
		return
	}
	body := arrow.ChildByFieldName("body")
	if body == nil {
		body = arrow
	}
	walkJSObjectArrowBodyEdges(fromID, filePath, body, src, result)
}

func walkJSObjectArrowBodyEdges(fromID, filePath string, node *sitter.Node, src []byte, result *basetypes.ExtractionResult) {
	if node == nil {
		return
	}
	if node.Type() == "call_expression" {
		line := int(node.StartPoint().Row) + 1
		if fn := node.ChildByFieldName("function"); fn != nil {
			switch fn.Type() {
			case "identifier":
				edge := &basetypes.Edge{
					From:     fromID,
					To:       "unresolved::" + fn.Content(src),
					Kind:     basetypes.EdgeCalls,
					FilePath: filePath,
					Line:     line,
				}
				stampReturnUsage(edge, classifyReturnUsage(node, src, jsTSReturnUsageSpec))
				result.Edges = append(result.Edges, edge)
			case "member_expression":
				prop := fn.ChildByFieldName("property")
				if prop != nil {
					edge := &basetypes.Edge{
						From:     fromID,
						To:       "unresolved::*." + prop.Content(src),
						Kind:     basetypes.EdgeCalls,
						FilePath: filePath,
						Line:     line,
					}
					stampReturnUsage(edge, classifyReturnUsage(node, src, jsTSReturnUsageSpec))
					result.Edges = append(result.Edges, edge)
				}
			}
		}
	}
	for i := 0; i < int(node.ChildCount()); i++ {
		walkJSObjectArrowBodyEdges(fromID, filePath, node.Child(i), src, result)
	}
}

func (e *JavaScriptExtractor) emitObjectArrowFieldWithCalls(m prequery.QueryResult, filePath, fileID string, src []byte, result *basetypes.ExtractionResult, calls *[]jsDeferredCall) (owner, member, id string) {
	owner, member, id = e.emitObjectArrowField(m, filePath, fileID, src, result)
	if id == "" {
		return owner, member, id
	}
	def := m.Captures["objfn.def"]
	if def == nil || def.Node == nil {
		return owner, member, id
	}
	if arrow := def.Node.ChildByFieldName("value"); arrow != nil {
		emitJSObjectArrowBodyEdges(id, filePath, arrow, src, result)
	}
	return owner, member, id
}
