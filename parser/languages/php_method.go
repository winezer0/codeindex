package languages

import (
	"fmt"

	"github.com/winezer0/codeindex/parser/basetypes"
	sitter "github.com/winezer0/codeindex/parser/tsitter"
)

func (e *PHPExtractor) extractFunction(
	node *sitter.Node, src []byte,
	filePath string, fileNode *basetypes.Node,
	result *basetypes.ExtractionResult, seen map[string]bool,
) {
	nameNode := e.findChildByFieldName(node, "name")
	if nameNode == nil {
		return
	}
	funcName := nameNode.Content(src)
	id := filePath + "::" + funcName
	if seen[id] {
		return
	}
	seen[id] = true
	startLine := int(node.StartPoint().Row) + 1
	endLine := int(node.EndPoint().Row) + 1
	meta := map[string]any{"visibility": VisibilityPublic}
	if doc := ExtractDocAbove(src, int(node.StartPoint().Row), DocLangBlockStar); doc != "" {
		meta["doc"] = doc
	}
	rt := phpReturnType(node, src)
	if rt != "" {
		meta["return_type"] = rt
	}
	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID: id, Kind: basetypes.KindFunction, Name: funcName,
		FilePath: filePath, StartLine: startLine, EndLine: endLine,
		Language: "php",
		Meta:     meta,
	})
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileNode.ID, To: id, Kind: basetypes.EdgeDefines, FilePath: filePath, Line: startLine,
	})
	if rt != "" && !phpBuiltinType(rt) {
		result.Edges = append(result.Edges, &basetypes.Edge{
			From: id, To: "unresolved::" + rt, Kind: basetypes.EdgeReturns, FilePath: filePath, Line: startLine,
		})
	}

	// Extract call sites within the function body.
	body := e.findChildByType(node, "compound_statement")
	if body != nil {
		e.extractCallSites(body, src, filePath, id, result)
	}
}

func (e *PHPExtractor) extractMethod(
	node *sitter.Node, src []byte,
	filePath string, fileNode *basetypes.Node,
	result *basetypes.ExtractionResult, seen map[string]bool,
	className string,
) {
	nameNode := e.findChildByFieldName(node, "name")
	if nameNode == nil {
		return
	}
	methodName := nameNode.Content(src)
	id := filePath + "::" + className + "." + methodName
	startLine := int(node.StartPoint().Row) + 1
	endLine := int(node.EndPoint().Row) + 1
	if seen[id] {
		id = filePath + "::" + className + "." + methodName + "_L" + fmt.Sprint(startLine)
	}
	if seen[id] {
		return
	}
	seen[id] = true
	meta := map[string]any{
		"receiver":    className,
		"scope_class": className,
		"visibility":  phpMemberVisibility(node, src),
	}
	if doc := ExtractDocAbove(src, int(node.StartPoint().Row), DocLangBlockStar); doc != "" {
		meta["doc"] = doc
	}
	// Return type: stamped so the chained-factory resolver (helpers_chaintype)
	// can infer `Foo::make()->...` receivers, and emitted as a return edge.
	rt := phpReturnType(node, src)
	if rt != "" {
		meta["return_type"] = rt
	}
	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID: id, Kind: basetypes.KindMethod, Name: methodName,
		FilePath: filePath, StartLine: startLine, EndLine: endLine,
		Language: "php",
		Meta:     meta,
	})
	if rt != "" && !phpBuiltinType(rt) {
		result.Edges = append(result.Edges, &basetypes.Edge{
			From: id, To: "unresolved::" + rt, Kind: basetypes.EdgeReturns, FilePath: filePath, Line: startLine,
		})
	}
	annotationSeen := map[string]bool{}
	emitPHPAnnotationEdgesFromAttrs(collectPhpAttributes(node, src), id, filePath, result, annotationSeen)
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileNode.ID, To: id, Kind: basetypes.EdgeDefines, FilePath: filePath, Line: startLine,
	})
	// MemberOf edge to containing class/interface.
	classID := filePath + "::" + className
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: id, To: classID, Kind: basetypes.EdgeMemberOf, FilePath: filePath, Line: startLine,
	})

	// Extract call sites within the method body.
	body := e.findChildByType(node, "compound_statement")
	if body != nil {
		e.extractCallSites(body, src, filePath, id, result)
	}
}

// phpMethodName returns the method identifier in a member_call_expression.
func phpMethodName(call *sitter.Node, src []byte) string {
	nameNode := call.ChildByFieldName("name")
	if nameNode != nil {
		return nameNode.Content(src)
	}
	return ""
}
