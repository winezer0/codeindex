package languages

import (
	"strings"

	"github.com/winezer0/codeindex/parser/basetypes"
	"github.com/winezer0/codeindex/parser/prequery"
	sitter "github.com/winezer0/codeindex/parser/tsitter"
)

// javaStaticFinalStringValue returns the literal of a Java
// `static final String NAME = "literal"` field declaration, or ("", false)
// for anything else (missing static/final, non-string or absent
// initializer). Modifier tokens are scanned the same way javaVisibility
// reads the `modifiers` child. Used to index Java string constants into the
// resolver's constVal so a cross-language const-ref Temporal dispatch
// resolves.
// javaIsStaticFinal reports whether a field declaration carries both `static`
// and `final` — the Java compile-time-constant shape.
func javaIsStaticFinal(decl *sitter.Node, src []byte) bool {
	if decl == nil {
		return false
	}
	hasStatic, hasFinal := false, false
	for i := 0; i < int(decl.ChildCount()); i++ {
		c := decl.Child(i)
		if c == nil || c.Type() != "modifiers" {
			continue
		}
		for j := 0; j < int(c.ChildCount()); j++ {
			switch c.Child(j).Type() {
			case "static":
				hasStatic = true
			case "final":
				hasFinal = true
			}
		}
	}
	return hasStatic && hasFinal
}

// javaPackageName returns the dotted name of the file's `package` declaration,
// or "".
func javaPackageName(root *sitter.Node, src []byte) string {
	for i := 0; i < int(root.NamedChildCount()); i++ {
		c := root.NamedChild(i)
		if c.Type() != "package_declaration" {
			continue
		}
		for j := 0; j < int(c.NamedChildCount()); j++ {
			id := c.NamedChild(j)
			if t := id.Type(); t == "scoped_identifier" || t == "identifier" {
				return strings.TrimSpace(id.Content(src))
			}
		}
	}
	return ""
}

// stampScopePkg records the enclosing package on every type/member node so a
// JVM symbol is attributable to its package without re-deriving it.
func stampScopePkg(result *basetypes.ExtractionResult, pkg string) {
	if pkg == "" {
		return
	}
	for _, n := range result.Nodes {
		if n == nil {
			continue
		}
		switch n.Kind {
		case basetypes.KindType, basetypes.KindInterface, basetypes.KindMethod, basetypes.KindField,
			basetypes.KindConstant, basetypes.KindVariable, basetypes.KindEnumMember:
			if n.Meta == nil {
				n.Meta = map[string]any{}
			}
			n.Meta["scope_pkg"] = pkg
		}
	}
}

func javaStaticFinalStringValue(decl *sitter.Node, src []byte) (string, bool) {
	if decl == nil {
		return "", false
	}
	hasStatic, hasFinal := false, false
	for i := 0; i < int(decl.ChildCount()); i++ {
		c := decl.Child(i)
		if c == nil || c.Type() != "modifiers" {
			continue
		}
		for j := 0; j < int(c.ChildCount()); j++ {
			tok := c.Child(j)
			if tok == nil {
				continue
			}
			switch tok.Type() {
			case "static":
				hasStatic = true
			case "final":
				hasFinal = true
			}
		}
	}
	if !hasStatic || !hasFinal {
		return "", false
	}
	for i := 0; i < int(decl.NamedChildCount()); i++ {
		c := decl.NamedChild(i)
		if c == nil || c.Type() != "variable_declarator" {
			continue
		}
		if val := c.ChildByFieldName("value"); val != nil && val.Type() == "string_literal" {
			return javaStringLiteralText(val, src), true
		}
	}
	return "", false
}

func (e *JavaExtractor) emitImport(m prequery.QueryResult, filePath, fileID string, result *basetypes.ExtractionResult) {
	path := m.Captures["import.path"]
	importPath := strings.ReplaceAll(path.Text, ".", "/")
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: "unresolved::import::" + importPath,
		Kind: basetypes.EdgeImports, FilePath: filePath, Line: path.StartLine + 1,
	})
}

// javaCollectAnnotations walks the `modifiers` child of a Java
// declaration and returns each annotation's bare name and verbatim
// argument text. Mirrors javaMethodHasAnnotation's traversal but
// returns every annotation rather than checking a single name.
func javaCollectAnnotations(decl *sitter.Node, src []byte) []javaAnnotation {
	if decl == nil {
		return nil
	}
	var out []javaAnnotation
	for i := 0; i < int(decl.NamedChildCount()); i++ {
		c := decl.NamedChild(i)
		if c == nil || c.Type() != "modifiers" {
			continue
		}
		for j := 0; j < int(c.NamedChildCount()); j++ {
			m := c.NamedChild(j)
			if m == nil {
				continue
			}
			if m.Type() != "marker_annotation" && m.Type() != "annotation" {
				continue
			}
			nameNode := m.ChildByFieldName("name")
			if nameNode == nil {
				continue
			}
			ann := javaAnnotation{
				name: nameNode.Content(src),
				line: int(m.StartPoint().Row) + 1,
			}
			if argNode := m.ChildByFieldName("arguments"); argNode != nil {
				txt := argNode.Content(src)
				if len(txt) >= 2 && txt[0] == '(' && txt[len(txt)-1] == ')' {
					txt = txt[1 : len(txt)-1]
				}
				ann.args = txt
			}
			out = append(out, ann)
		}
	}
	return out
}

type javaAnnotation struct {
	name string
	args string
	line int
}

// emitJavaThrowsEdges walks a method_declaration's `throws_clause`
// child and emits one EdgeThrows per declared exception type. Java's
// throws clause is the canonical compiler-checked source of an
// exception contract — every checked exception that can propagate
// must appear here, so the resulting edges form a complete
// error-surface for downstream queries.
func emitJavaThrowsEdges(methodNode *sitter.Node, src []byte, fromID, filePath string, line int, result *basetypes.ExtractionResult) {
	if methodNode == nil {
		return
	}
	for i := 0; i < int(methodNode.ChildCount()); i++ {
		c := methodNode.Child(i)
		if c == nil || c.Type() != "throws" {
			continue
		}
		for j := 0; j < int(c.ChildCount()); j++ {
			t := c.Child(j)
			if t == nil {
				continue
			}
			tt := t.Type()
			if tt != "type_identifier" && tt != "scoped_type_identifier" && tt != "generic_type" {
				continue
			}
			name := strings.TrimSpace(t.Content(src))
			// For scoped_type_identifier (java.io.IOException), keep
			// the trailing identifier — that's what the type-resolver
			// can land on.
			if i := strings.LastIndex(name, "."); i >= 0 {
				name = name[i+1:]
			}
			if i := strings.Index(name, "<"); i >= 0 {
				name = name[:i]
			}
			if name == "" {
				continue
			}
			result.Edges = append(result.Edges, &basetypes.Edge{
				From:     fromID,
				To:       "unresolved::" + name,
				Kind:     basetypes.EdgeThrows,
				FilePath: filePath,
				Line:     line,
				Origin:   basetypes.OriginASTResolved,
			})
		}
	}
}

func emitJavaAnnotationEdges(anns []javaAnnotation, fromID, filePath string, result *basetypes.ExtractionResult, seen map[string]bool) {
	for _, a := range anns {
		if a.name == "" {
			continue
		}
		EmitAnnotationEdge(fromID, "java", a.name, a.args, filePath, a.line, result, seen)
	}
}

// javaMethodHasAnnotation reports whether a method_declaration node
// carries a top-level annotation of the given name (e.g. "Bean",
// "Autowired"). The tree-sitter-java grammar places annotations inside
// a `modifiers` wrapper as either `marker_annotation` (no args) or
// `annotation` (with args). Name is the bare identifier after @.
func javaMethodHasAnnotation(methodNode *sitter.Node, src []byte, name string) bool {
	for i := 0; i < int(methodNode.NamedChildCount()); i++ {
		c := methodNode.NamedChild(i)
		if c == nil || c.Type() != "modifiers" {
			continue
		}
		for j := 0; j < int(c.NamedChildCount()); j++ {
			m := c.NamedChild(j)
			if m == nil {
				continue
			}
			if m.Type() != "marker_annotation" && m.Type() != "annotation" {
				continue
			}
			nameNode := m.ChildByFieldName("name")
			if nameNode != nil && nameNode.Content(src) == name {
				return true
			}
		}
	}
	return false
}

// extractJavaMethodReturnType walks a method_declaration node to find
// the return type child (typically a type_identifier) and returns the
// normalized type name.
func extractJavaMethodReturnType(methodNode *sitter.Node, src []byte) string {
	for i := 0; i < int(methodNode.NamedChildCount()); i++ {
		child := methodNode.NamedChild(i)
		switch child.Type() {
		case "type_identifier":
			return normalizeJavaTypeName(child.Content(src))
		case "generic_type":
			// e.g., List<User> — take the first named child (the base type).
			if child.NamedChildCount() > 0 {
				return normalizeJavaTypeName(child.NamedChild(0).Content(src))
			}
		case "array_type":
			return normalizeJavaTypeName(child.Content(src))
		}
	}
	return ""
}

// extractJavaParentClass returns the direct superclass of a Java
// class_declaration, or "" when the class has no `extends` clause.
// Used by the scope-based static resolver to walk the inheritance
// chain when an unqualified call inside the class doesn't bind to a
// method on the class itself.
func extractJavaParentClass(classNode *sitter.Node, src []byte) string {
	if classNode == nil {
		return ""
	}
	sup := classNode.ChildByFieldName("superclass")
	if sup == nil {
		return ""
	}
	for i := 0; i < int(sup.NamedChildCount()); i++ {
		child := sup.NamedChild(i)
		switch child.Type() {
		case "type_identifier", "generic_type", "scoped_type_identifier":
			text := strings.TrimSpace(child.Content(src))
			// Strip generic parameters for the lookup key — the
			// scope resolver matches against the class's plain name.
			if i := strings.IndexAny(text, "<"); i > 0 {
				text = text[:i]
			}
			if i := strings.LastIndex(text, "."); i > 0 {
				text = text[i+1:]
			}
			return text
		}
	}
	return ""
}

// extractJavaImplements extracts implements relationships from class declarations.
// Java AST structure: interfaces field -> super_interfaces -> type_list -> type_identifier(s)
func (e *JavaExtractor) extractJavaImplements(
	classNode *sitter.Node, src []byte,
	filePath string, classID string,
	imports map[string]string,
	result *basetypes.ExtractionResult,
) {
	if classNode == nil {
		return
	}

	// 查找 interfaces 节点（Java tree-sitter 中 implements 子句的字段名是 interfaces）
	supIfaces := classNode.ChildByFieldName("interfaces")
	if supIfaces == nil {
		return
	}

	// super_interfaces 的第一个 named child 是 type_list
	var typeList *sitter.Node
	for i := 0; i < int(supIfaces.NamedChildCount()); i++ {
		child := supIfaces.NamedChild(i)
		if child.Type() == "type_list" {
			typeList = child
			break
		}
	}
	if typeList == nil {
		return
	}

	// 遍历 type_list 的子节点，提取所有 type_identifier
	for i := 0; i < int(typeList.ChildCount()); i++ {
		child := typeList.Child(i)
		// 跳过逗号
		if child.Type() == "," {
			continue
		}

		// 提取接口名
		switch child.Type() {
		case "type_identifier", "scoped_type_identifier", "generic_type":
			ifaceRef := strings.TrimSpace(child.Content(src))
			ifaceName := ifaceRef
			// 去掉泛型参数
			if idx := strings.Index(ifaceName, "<"); idx >= 0 {
				ifaceName = ifaceName[:idx]
			}
			// 提取短名（去掉包路径）
			if idx := strings.LastIndex(ifaceName, "."); idx >= 0 {
				ifaceName = ifaceName[idx+1:]
			}

			ifaceID := filePath + "::" + ifaceName
			// 如果接口不在当前文件定义，指向unresolved
			if !isJavaNodeDefined(result, ifaceID) {
				if imp, ok := imports[ifaceName]; ok && imp != "" {
					ifaceID = "unresolved::import::" + imp
				} else {
					ifaceID = "unresolved::" + ifaceName
				}
			}

			line := int(classNode.StartPoint().Row) + 1
			edge := &basetypes.Edge{
				From:     classID,
				To:       ifaceID,
				Kind:     basetypes.EdgeImplements,
				FilePath: filePath,
				Line:     line,
			}
			if imp, ok := imports[ifaceName]; ok {
				edge.Meta = map[string]any{
					"import_path":    imp,
					"qualified_name": strings.TrimSpace(strings.Split(ifaceRef, "<")[0]),
				}
			}
			result.Edges = append(result.Edges, edge)
		}
	}
}

// isJavaNodeDefined checks if a node ID is already defined in the extraction result.
func isJavaNodeDefined(result *basetypes.ExtractionResult, nodeID string) bool {
	for _, node := range result.Nodes {
		if node.ID == nodeID {
			return true
		}
	}
	return false
}

// inferTypeFromJavaNewExpr extracts the class name from an object_creation_expression node.
// new User(...) -> "User", new ArrayList<String>() -> "ArrayList"
func inferTypeFromJavaNewExpr(node *sitter.Node, src []byte) string {
	for i := 0; i < int(node.NamedChildCount()); i++ {
		child := node.NamedChild(i)
		if child.Type() == "type_identifier" {
			name := child.Content(src)
			if len(name) > 0 && name[0] >= 'A' && name[0] <= 'Z' {
				return name
			}
		}
	}
	return ""
}
