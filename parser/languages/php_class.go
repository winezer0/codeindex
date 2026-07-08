package languages

import (
	"github.com/winezer0/codeindex/parser/basetypes"
	sitter "github.com/winezer0/codeindex/parser/tsitter"
)

// extractPhpMembers walks a class/trait/interface/enum body, emitting methods,
// class constants, properties, trait-use edges, and enum cases. Returns the
// method_declaration nodes by name for the framework-dispatch post-passes.
func (e *PHPExtractor) extractPhpMembers(
	body *sitter.Node, src []byte,
	filePath string, fileNode *basetypes.Node,
	result *basetypes.ExtractionResult, seen map[string]bool,
	ownerName, ownerID string,
) map[string]*sitter.Node {
	methodNodes := make(map[string]*sitter.Node)
	for i := 0; i < int(body.NamedChildCount()); i++ {
		child := body.NamedChild(i)
		switch child.Type() {
		case "method_declaration":
			if n := e.findChildByFieldName(child, "name"); n != nil {
				methodNodes[n.Content(src)] = child
			}
			e.extractMethod(child, src, filePath, fileNode, result, seen, ownerName)
		case "const_declaration":
			e.extractPhpClassConst(child, src, filePath, fileNode, result, seen, ownerName, ownerID)
		case "property_declaration":
			e.extractPhpProperty(child, src, filePath, fileNode, result, seen, ownerName, ownerID)
		case "use_declaration":
			e.extractPhpTraitUse(child, src, filePath, ownerID, result)
		case "enum_case":
			e.extractPhpEnumCase(child, src, filePath, fileNode, result, seen, ownerName, ownerID)
		}
	}
	return methodNodes
}

// extractPhpProperty emits each typed property in a class/trait body as a field.
func (e *PHPExtractor) extractPhpProperty(
	node *sitter.Node, src []byte,
	filePath string, fileNode *basetypes.Node,
	result *basetypes.ExtractionResult, seen map[string]bool,
	ownerName, ownerID string,
) {
	vis := phpMemberVisibility(node, src)
	propType := phpPropertyType(node, src)
	for i := 0; i < int(node.NamedChildCount()); i++ {
		pe := node.NamedChild(i)
		if pe.Type() != "property_element" {
			continue
		}
		vn := e.findChildByType(pe, "variable_name")
		if vn == nil {
			continue
		}
		nameNode := e.findChildByType(vn, "name")
		if nameNode == nil {
			continue
		}
		name := nameNode.Content(src)
		line := int(pe.StartPoint().Row) + 1
		id, ok := disambiguateID(seen, filePath+"::"+ownerName+"."+name, line)
		if !ok {
			continue
		}
		meta := map[string]any{"receiver": ownerName, "visibility": vis}
		if propType != "" {
			meta["field_type"] = propType
		}
		result.Nodes = append(result.Nodes, &basetypes.Node{
			ID: id, Kind: basetypes.KindField, Name: name,
			FilePath: filePath, StartLine: line, EndLine: line, Language: "php", Meta: meta,
		})
		result.Edges = append(result.Edges, &basetypes.Edge{
			From: fileNode.ID, To: id, Kind: basetypes.EdgeDefines, FilePath: filePath, Line: line,
		})
		result.Edges = append(result.Edges, &basetypes.Edge{
			From: id, To: ownerID, Kind: basetypes.EdgeMemberOf, FilePath: filePath, Line: line,
		})
	}
}

// extractPhpClassConst emits each `const NAME = ...` in a class/interface/enum
// body as a class-scoped constant member.
func (e *PHPExtractor) extractPhpClassConst(
	node *sitter.Node, src []byte,
	filePath string, fileNode *basetypes.Node,
	result *basetypes.ExtractionResult, seen map[string]bool,
	ownerName, ownerID string,
) {
	vis := phpMemberVisibility(node, src)
	for i := 0; i < int(node.NamedChildCount()); i++ {
		ce := node.NamedChild(i)
		if ce.Type() != "const_element" {
			continue
		}
		nameNode := e.findChildByType(ce, "name")
		if nameNode == nil {
			continue
		}
		name := nameNode.Content(src)
		line := int(ce.StartPoint().Row) + 1
		id, ok := disambiguateID(seen, filePath+"::"+ownerName+"."+name, line)
		if !ok {
			continue
		}
		result.Nodes = append(result.Nodes, &basetypes.Node{
			ID: id, Kind: basetypes.KindConstant, Name: name,
			FilePath: filePath, StartLine: line, EndLine: line, Language: "php",
			Meta: map[string]any{"receiver": ownerName, "visibility": vis},
		})
		result.Edges = append(result.Edges, &basetypes.Edge{
			From: fileNode.ID, To: id, Kind: basetypes.EdgeDefines, FilePath: filePath, Line: line,
		})
		result.Edges = append(result.Edges, &basetypes.Edge{
			From: id, To: ownerID, Kind: basetypes.EdgeMemberOf, FilePath: filePath, Line: line,
		})
	}
}
func (e *PHPExtractor) extractClass(
	node *sitter.Node, src []byte,
	filePath string, fileNode *basetypes.Node,
	result *basetypes.ExtractionResult, seen map[string]bool,
) {
	nameNode := e.findChildByFieldName(node, "name")
	if nameNode == nil {
		return
	}
	className := nameNode.Content(src)
	id := filePath + "::" + className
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
	if parent := extractPhpParentClass(node, src); parent != "" {
		meta["scope_parent"] = parent

		// 创建 extends 边：子类 → 父类
		parentID := filePath + "::" + parent
		if !isNodeDefined(result, parentID) {
			parentID = "unresolved::" + parent
		}
		result.Edges = append(result.Edges, &basetypes.Edge{
			From:     id,
			To:       parentID,
			Kind:     basetypes.EdgeExtends,
			FilePath: filePath,
			Line:     startLine,
		})
	}

	// 提取 implements 边：类 → 接口
	e.extractPhpImplements(node, src, filePath, id, result)

	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID: id, Kind: basetypes.KindType, Name: className,
		FilePath: filePath, StartLine: startLine, EndLine: endLine,
		Language: "php",
		Meta:     meta,
	})
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileNode.ID, To: id, Kind: basetypes.EdgeDefines, FilePath: filePath, Line: startLine,
	})
	annotationSeen := map[string]bool{}
	emitPHPAnnotationEdgesFromAttrs(collectPhpAttributes(node, src), id, filePath, result, annotationSeen)

	// Extract methods, constants, properties, and trait uses inside the body.
	body := e.findChildByType(node, "declaration_list")
	if body == nil {
		return
	}
	methodNodes := e.extractPhpMembers(body, src, filePath, fileNode, result, seen, className, id)
	// Laravel-specific dispatch passes — run after methods are in the
	// graph so action-method IDs are resolvable by name:
	//   1. Controller middleware: `$this->middleware(X)->only([...])`
	//      in the constructor → edges from each action to X.handle.
	//   2. Service provider bindings: `$this->app->bind/singleton(A,B)`
	//      in register() → EdgeProvides from the provider class.
	e.emitLaravelMiddleware(methodNodes, src, filePath, className, result)
	e.emitLaravelBindings(methodNodes, src, filePath, className, result)
	// Symfony attribute-based dispatch: #[AsEventListener] binds a
	// method (or whole class) to an event class as a listener. The
	// framework calls the listener at event-dispatch time with no
	// explicit call site; the attribute is the only static signal.
	e.emitSymfonyAttributeDispatch(node, methodNodes, src, filePath, className, result)
}
