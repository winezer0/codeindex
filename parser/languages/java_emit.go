package languages

import (
	"fmt"
	"strings"

	"github.com/winezer0/codeindex/parser/basetypes"
	"github.com/winezer0/codeindex/parser/prequery"
	sitter "github.com/winezer0/codeindex/parser/tsitter"
)

// --- Per-match emit helpers -----------------------------------------

func (e *JavaExtractor) emitClass(m prequery.QueryResult, filePath, fileID string, src []byte, result *basetypes.ExtractionResult, seen, annotationSeen map[string]bool, imports map[string]string) {
	name := m.Captures["class.name"].Text
	def := m.Captures["class.def"]
	id := filePath + "::" + name
	if seen[id] {
		return
	}
	seen[id] = true
	meta := map[string]any{"visibility": javaVisibility(def.Node, src, VisibilityPackage)}
	if doc := ExtractDocAbove(src, def.StartLine, DocLangBlockStar); doc != "" {
		meta["doc"] = doc
	}
	// Direct superclass — populated for the scope-based static
	// resolver's super-method walk. `superclass` field is the Java
	// tree-sitter name for `extends X`.
	if parent := extractJavaParentClass(def.Node, src); parent != "" {
		meta["scope_parent"] = parent

		// 创建 extends 边：子类 → 父类
		parentID := filePath + "::" + parent
		if !isJavaNodeDefined(result, parentID) {
			if imp, ok := imports[parent]; ok && imp != "" {
				parentID = "unresolved::import::" + imp
			} else {
				parentID = "unresolved::" + parent
			}
		}
		edge := &basetypes.Edge{
			From:     id,
			To:       parentID,
			Kind:     basetypes.EdgeExtends,
			FilePath: filePath,
			Line:     def.StartLine + 1,
		}
		if strings.HasPrefix(parentID, "unresolved::") {
			if imp, ok := imports[parent]; ok {
				edge.Meta = map[string]any{"import_path": imp}
			}
		}
		result.Edges = append(result.Edges, edge)
	}

	// 提取 implements 边：类 → 接口
	e.extractJavaImplements(def.Node, src, filePath, id, imports, result)

	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID: id, Kind: basetypes.KindType, Name: name,
		FilePath: filePath, StartLine: def.StartLine + 1, EndLine: def.EndLine + 1,
		Language: "java",
		Meta:     meta,
	})
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: id, Kind: basetypes.EdgeDefines, FilePath: filePath, Line: def.StartLine + 1,
	})
	emitJavaAnnotationEdges(javaCollectAnnotations(def.Node, src), id, filePath, result, annotationSeen)
	emitJavaGenericParamNodes(id, def.Node, src, filePath, def.StartLine+1, result)
	// JPA model attribution: @Entity / @Table → EdgeModelsTable.
	emitJavaORMEdges(def.Node, src, id, name, filePath, result)
}

// emitAnonymousClass indexes a Java anonymous class — `new T() { ...members }`
// — as a synthetic KindType node with an EdgeExtends to the instantiated type
// T. The anonymous subclass implicitly extends (for a class) or implements
// (for an interface) T; we cannot tell which at extraction time, so we emit
// `extends` and let the interface→implementation resolver, which handles both,
// bridge T's methods to the overrides. Without a node for the anonymous class
// the override site is invisible to call resolution.
func (e *JavaExtractor) emitAnonymousClass(m prequery.QueryResult, filePath, fileID string, src []byte, result *basetypes.ExtractionResult, seen map[string]bool) {
	def := m.Captures["anon.def"]
	baseType := inferTypeFromJavaNewExpr(def.Node, src)
	if baseType == "" {
		return
	}
	line := def.StartLine + 1
	name := fmt.Sprintf("%s$anon@%d", baseType, line)
	id := filePath + "::" + name
	if seen[id] {
		return
	}
	seen[id] = true
	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID: id, Kind: basetypes.KindType, Name: name,
		FilePath: filePath, StartLine: line, EndLine: def.EndLine + 1,
		Language: "java",
		Meta:     map[string]any{"anonymous": true, "scope_parent": baseType},
	})
	result.Edges = append(result.Edges,
		&basetypes.Edge{From: fileID, To: id, Kind: basetypes.EdgeDefines, FilePath: filePath, Line: line},
		&basetypes.Edge{From: id, To: "unresolved::" + baseType, Kind: basetypes.EdgeExtends, FilePath: filePath, Line: line, Origin: basetypes.OriginASTInferred},
	)
}

// javaVisibility scans the `modifiers` child of a Java declaration for
// a public/private/protected token. Returns defaultVis when no
// modifier is present (e.g. package-private at top level).
func javaVisibility(decl *sitter.Node, src []byte, defaultVis string) string {
	if decl == nil {
		return defaultVis
	}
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
			case "public":
				return VisibilityPublic
			case "private":
				return VisibilityPrivate
			case "protected":
				return VisibilityProtected
			}
		}
	}
	return defaultVis
}

func (e *JavaExtractor) emitInterface(m prequery.QueryResult, filePath, fileID string, src []byte, result *basetypes.ExtractionResult, seen, annotationSeen map[string]bool) {
	name := m.Captures["iface.name"].Text
	def := m.Captures["iface.def"]
	id := filePath + "::" + name
	if seen[id] {
		return
	}
	seen[id] = true
	meta := map[string]any{"visibility": javaVisibility(def.Node, src, VisibilityPackage)}
	if doc := ExtractDocAbove(src, def.StartLine, DocLangBlockStar); doc != "" {
		meta["doc"] = doc
	}
	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID: id, Kind: basetypes.KindInterface, Name: name,
		FilePath: filePath, StartLine: def.StartLine + 1, EndLine: def.EndLine + 1,
		Language: "java",
		Meta:     meta,
	})
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: id, Kind: basetypes.EdgeDefines, FilePath: filePath, Line: def.StartLine + 1,
	})
	emitJavaAnnotationEdges(javaCollectAnnotations(def.Node, src), id, filePath, result, annotationSeen)
	emitJavaGenericParamNodes(id, def.Node, src, filePath, def.StartLine+1, result)
}

func (e *JavaExtractor) emitEnum(m prequery.QueryResult, filePath, fileID string, src []byte, result *basetypes.ExtractionResult, seen, annotationSeen map[string]bool) {
	name := m.Captures["enum.name"].Text
	def := m.Captures["enum.def"]
	id := filePath + "::" + name
	if seen[id] {
		return
	}
	seen[id] = true
	meta := map[string]any{
		"kind":       "enum",
		"visibility": javaVisibility(def.Node, src, VisibilityPackage),
	}
	if doc := ExtractDocAbove(src, def.StartLine, DocLangBlockStar); doc != "" {
		meta["doc"] = doc
	}
	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID: id, Kind: basetypes.KindType, Name: name,
		FilePath: filePath, StartLine: def.StartLine + 1, EndLine: def.EndLine + 1,
		Language: "java",
		Meta:     meta,
	})
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: id, Kind: basetypes.EdgeDefines,
		FilePath: filePath, Line: def.StartLine + 1,
	})
	emitJavaAnnotationEdges(javaCollectAnnotations(def.Node, src), id, filePath, result, annotationSeen)
}

func (e *JavaExtractor) emitEnumMember(m prequery.QueryResult, filePath string, src []byte, result *basetypes.ExtractionResult) {
	def := m.Captures["enum_member.def"]
	enumNode := findEnclosingJavaContainer(def.Node, "enum_declaration")
	if enumNode == nil {
		return
	}
	enumName := javaIdentifierName(enumNode, src)
	if enumName == "" {
		return
	}
	memberName := m.Captures["enum_member.name"].Text
	enumID := filePath + "::" + enumName
	memberID := enumID + "." + memberName
	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID: memberID, Kind: basetypes.KindEnumMember, Name: memberName,
		FilePath:  filePath,
		StartLine: def.StartLine + 1,
		EndLine:   def.EndLine + 1,
		Language:  "java",
		Meta:      map[string]any{"receiver": enumName, "enum": enumID},
	})
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: memberID, To: enumID, Kind: basetypes.EdgeMemberOf,
		FilePath: filePath, Line: def.StartLine + 1,
	})
}

func (e *JavaExtractor) emitMethod(m prequery.QueryResult, filePath, fileID string, src []byte, result *basetypes.ExtractionResult, seen, annotationSeen map[string]bool, ifaceMethods map[string][]string, rnModules map[string]string) {
	name := m.Captures["method.name"].Text
	def := m.Captures["method.def"]
	startLine1 := def.StartLine + 1
	lineKey := filePath + "::_method_L" + fmt.Sprint(startLine1)
	if seen[lineKey] {
		return
	}
	seen[lineKey] = true

	enclosing := findEnclosingJavaContainerAny(def.Node, "class_declaration", "interface_declaration", "enum_declaration")

	// Inside a class — emit as receiver-qualified method (the only
	// container the legacy extractor's class-method query matched).
	if enclosing != nil && enclosing.Type() == "class_declaration" {
		className := javaIdentifierName(enclosing, src)
		if className == "" {
			return
		}
		id := filePath + "::" + className + "." + name
		if seen[id] {
			id = filePath + "::" + className + "." + name + "_L" + fmt.Sprint(startLine1)
		}
		if seen[id] {
			return
		}
		seen[id] = true
		node := &basetypes.Node{
			ID: id, Kind: basetypes.KindMethod, Name: name,
			FilePath: filePath, StartLine: startLine1, EndLine: def.EndLine + 1,
			Language: "java",
			Meta: map[string]any{
				"receiver":    className,
				"scope_class": className,
				"visibility":  javaVisibility(def.Node, src, VisibilityPackage),
			},
		}
		if def.Node != nil {
			if rt := extractJavaMethodReturnType(def.Node, src); rt != "" {
				node.Meta["return_type"] = rt
			}
		}
		if doc := ExtractDocAbove(src, def.StartLine, DocLangBlockStar); doc != "" {
			node.Meta["doc"] = doc
		}
		if def.Node != nil {
			if body := def.Node.ChildByFieldName("body"); body != nil {
				StampFunctionMetrics(node, body, "java")
			}
		}
		// React Native: an @ReactMethod method is callable from JS as
		// NativeModules.<module>.<method>(...). Stamp the JS module +
		// method so the bridge synthesizer can land the JS call here.
		if def.Node != nil && javaHasReactMethod(javaCollectAnnotations(def.Node, src)) {
			node.Meta["rn_method"] = name
			if mod := rnModules[className]; mod != "" {
				node.Meta["rn_module"] = mod
			} else {
				node.Meta["rn_module"] = className
			}
		}
		result.Nodes = append(result.Nodes, node)
		result.Edges = append(result.Edges, &basetypes.Edge{
			From: fileID, To: id, Kind: basetypes.EdgeDefines, FilePath: filePath, Line: startLine1,
		})
		classID := filePath + "::" + className
		result.Edges = append(result.Edges, &basetypes.Edge{
			From: id, To: classID, Kind: basetypes.EdgeMemberOf, FilePath: filePath, Line: startLine1,
		})

		// Spring @Bean factory methods: when a method in a
		// @Configuration class is decorated with @Bean, Spring calls
		// it at context-init to produce a bean of the method's return
		// type. Emit an EdgeProvides from the config class to the
		// method so the indexer's DI post-pass links consumers typed
		// as the return type back to this factory.
		if def.Node != nil && javaMethodHasAnnotation(def.Node, src, "Bean") {
			if rt, _ := node.Meta["return_type"].(string); rt != "" {
				result.Edges = append(result.Edges, &basetypes.Edge{
					From:     classID,
					To:       id,
					Kind:     basetypes.EdgeProvides,
					FilePath: filePath,
					Line:     startLine1,
					Meta: map[string]any{
						"provides_for": rt,
						"binding":      "bean",
					},
				})
			}
		}
		emitJavaAnnotationEdges(javaCollectAnnotations(def.Node, src), id, filePath, result, annotationSeen)
		emitJavaThrowsEdges(def.Node, src, id, filePath, startLine1, result)
		emitJavaFunctionShape(id, def.Node, src, filePath, startLine1, result)
		return
	}

	// Interface method — record the name for IMPLEMENTS inference and
	// emit as receiver-qualified method (mirrors class method IDs).
	if enclosing != nil && enclosing.Type() == "interface_declaration" {
		ifaceName := javaIdentifierName(enclosing, src)
		if ifaceName == "" {
			return
		}
		ifaceMethods[ifaceName] = append(ifaceMethods[ifaceName], name)

		id := filePath + "::" + ifaceName + "." + name
		if seen[id] {
			id = filePath + "::" + ifaceName + "." + name + "_L" + fmt.Sprint(startLine1)
		}
		if seen[id] {
			return
		}
		seen[id] = true

		node := &basetypes.Node{
			ID: id, Kind: basetypes.KindMethod, Name: name,
			FilePath: filePath, StartLine: startLine1, EndLine: def.EndLine + 1,
			Language: "java",
			Meta: map[string]any{
				"receiver":     ifaceName,
				"scope_iface":  ifaceName,
				"visibility":   VisibilityPublic,
				"is_abstract":  true,
				"is_interface": true,
			},
		}
		if def.Node != nil {
			if rt := extractJavaMethodReturnType(def.Node, src); rt != "" {
				node.Meta["return_type"] = rt
			}
		}
		if doc := ExtractDocAbove(src, def.StartLine, DocLangBlockStar); doc != "" {
			node.Meta["doc"] = doc
		}
		result.Nodes = append(result.Nodes, node)
		result.Edges = append(result.Edges, &basetypes.Edge{
			From: fileID, To: id, Kind: basetypes.EdgeDefines, FilePath: filePath, Line: startLine1,
		})
		ifaceID := filePath + "::" + ifaceName
		result.Edges = append(result.Edges, &basetypes.Edge{
			From: id, To: ifaceID, Kind: basetypes.EdgeMemberOf, FilePath: filePath, Line: startLine1,
		})

		emitJavaAnnotationEdges(javaCollectAnnotations(def.Node, src), id, filePath, result, annotationSeen)
		emitJavaThrowsEdges(def.Node, src, id, filePath, startLine1, result)
		emitJavaFunctionShape(id, def.Node, src, filePath, startLine1, result)
		return
	}

	// Fallback: enum method, interface method, or method outside any
	// container — emit flat (legacy `javaQMethod` fallback path).
	id := filePath + "::" + name
	if seen[id] {
		id = filePath + "::" + name + "_L" + fmt.Sprint(startLine1)
	}
	if seen[id] {
		return
	}
	seen[id] = true
	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID: id, Kind: basetypes.KindMethod, Name: name,
		FilePath: filePath, StartLine: startLine1, EndLine: def.EndLine + 1,
		Language: "java",
	})
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: id, Kind: basetypes.EdgeDefines, FilePath: filePath, Line: startLine1,
	})
	emitJavaAnnotationEdges(javaCollectAnnotations(def.Node, src), id, filePath, result, annotationSeen)
	emitJavaFunctionShape(id, def.Node, src, filePath, startLine1, result)
}

func (e *JavaExtractor) emitConstructor(m prequery.QueryResult, filePath, fileID string, src []byte, result *basetypes.ExtractionResult, seen map[string]bool) {
	def := m.Captures["ctor.def"]
	startLine1 := def.StartLine + 1
	lineKey := filePath + "::_ctor_L" + fmt.Sprint(startLine1)
	if seen[lineKey] {
		return
	}
	seen[lineKey] = true

	enclosing := findEnclosingJavaContainer(def.Node, "class_declaration")
	if enclosing == nil {
		// Legacy fallback path — constructor outside a class. The
		// tree-sitter-java grammar makes this unreachable in valid
		// source, but keep parity with the old extractor.
		name := m.Captures["ctor.name"].Text
		id := filePath + "::" + name + ".<init>"
		if seen[id] {
			return
		}
		seen[id] = true
		result.Nodes = append(result.Nodes, &basetypes.Node{
			ID: id, Kind: basetypes.KindMethod, Name: name + ".<init>",
			FilePath: filePath, StartLine: startLine1, EndLine: def.EndLine + 1,
			Language: "java",
		})
		result.Edges = append(result.Edges, &basetypes.Edge{
			From: fileID, To: id, Kind: basetypes.EdgeDefines, FilePath: filePath, Line: startLine1,
		})
		return
	}

	className := javaIdentifierName(enclosing, src)
	if className == "" {
		return
	}
	id := filePath + "::" + className + ".<init>"
	if seen[id] {
		id = filePath + "::" + className + ".<init>_L" + fmt.Sprint(startLine1)
	}
	if seen[id] {
		return
	}
	seen[id] = true
	// Stash param-type text so the indexer's Spring-bean post-pass can
	// match consumers to factory methods by type name.
	meta := map[string]any{"receiver": className}
	if params := javaParamsSource(def.Node, src); params != "" {
		meta["params_src"] = params
	}
	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID: id, Kind: basetypes.KindMethod, Name: className + ".<init>",
		FilePath: filePath, StartLine: startLine1, EndLine: def.EndLine + 1,
		Language: "java",
		Meta:     meta,
	})
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: id, Kind: basetypes.EdgeDefines, FilePath: filePath, Line: startLine1,
	})
	classID := filePath + "::" + className
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: id, To: classID, Kind: basetypes.EdgeMemberOf, FilePath: filePath, Line: startLine1,
	})
	// Constructor params land in the same shape as method params:
	// EdgeParamOf + EdgeTypedAs are how Spring's @Autowired CDI
	// post-pass figures out which beans flow in.
	emitJavaFunctionShape(id, def.Node, src, filePath, startLine1, result)
}

func (e *JavaExtractor) emitField(m prequery.QueryResult, filePath, fileID string, src []byte, result *basetypes.ExtractionResult, seen map[string]bool) {
	def := m.Captures["fvar.def"]
	enclosing := findEnclosingJavaContainer(def.Node, "class_declaration")
	if enclosing == nil {
		return
	}
	className := javaIdentifierName(enclosing, src)
	if className == "" {
		return
	}
	name := m.Captures["fvar.name"].Text
	id := filePath + "::" + className + "." + name
	if seen[id] {
		return
	}
	seen[id] = true
	meta := map[string]any{
		"receiver":   className,
		"visibility": javaVisibility(def.Node, src, VisibilityPackage),
	}
	if t := def.Node.ChildByFieldName("type"); t != nil {
		meta["field_type"] = strings.TrimSpace(t.Content(src))
	}
	if doc := ExtractDocAbove(src, def.StartLine, DocLangBlockStar); doc != "" {
		meta["doc"] = doc
	}
	// A `static final String X = "literal"` is a Java string constant. Stamp
	// its literal under the same Meta["value"] key Go string constants use, so
	// the resolver's constVal index can resolve a const-ref Temporal dispatch
	// (`invoker.invokeAsync(Constants.X, …)`) cross-language to the registered
	// Go workflow/activity. Keyed by the field NAME (the dispatch records the
	// trailing identifier).
	if v, ok := javaStaticFinalStringValue(def.Node, src); ok {
		meta["value"] = v
	}
	// `static final` is a Java compile-time constant — classify it as
	// KindConstant so it joins the value-reference impact surface.
	fieldKind := basetypes.KindField
	if javaIsStaticFinal(def.Node, src) {
		fieldKind = basetypes.KindConstant
	}
	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID: id, Kind: fieldKind, Name: name,
		FilePath: filePath, StartLine: def.StartLine + 1, EndLine: def.EndLine + 1,
		Language: "java",
		Meta:     meta,
	})
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: id, Kind: basetypes.EdgeDefines, FilePath: filePath, Line: def.StartLine + 1,
	})
	classID := filePath + "::" + className
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: id, To: classID, Kind: basetypes.EdgeMemberOf, FilePath: filePath, Line: def.StartLine + 1,
	})
}
