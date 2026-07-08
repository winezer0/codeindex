package languages

import (
	"fmt"
	"strings"

	"github.com/winezer0/codeindex/parser/basetypes"
	"github.com/winezer0/codeindex/parser/prequery"
	sitter "github.com/winezer0/codeindex/parser/tsitter"
)

// --- Per-match emit helpers -----------------------------------------

// emitClassOrInterface inspects the children of a class_declaration to
// classify it as a Kotlin class (KindType), interface (KindInterface),
// or enum (KindType + Meta["kind"]="enum"). For enums it also walks
// the enum_class_body to emit one variable node per enum_entry. This
// replaces the legacy extractClassesAndInterfaces walkNodes pass.
func (e *KotlinExtractor) emitClassOrInterface(m prequery.QueryResult, filePath, fileID string, src []byte, result *basetypes.ExtractionResult, seen, annotationSeen map[string]bool) {
	def := m.Captures["class.def"]
	name := m.Captures["class.name"].Text
	id := filePath + "::" + name
	if seen[id] {
		return
	}

	isInterface := false
	var enumBody *sitter.Node
	if def.Node != nil {
		for i := 0; i < int(def.Node.ChildCount()); i++ {
			child := def.Node.Child(i)
			switch child.Type() {
			case "interface":
				isInterface = true
			case "enum_class_body":
				enumBody = child
			}
		}
	}

	kind := basetypes.KindType
	meta := map[string]any{"visibility": kotlinVisibility(def.Node, src)}
	if _, kmpRole := kotlinModifierFlags(def.Node, src); kmpRole != "" {
		meta["kmp_role"] = kmpRole
	}
	switch {
	case isInterface:
		kind = basetypes.KindInterface
	case enumBody != nil:
		meta["kind"] = "enum"
	}
	if doc := ExtractDocAbove(src, def.StartLine, DocLangBlockStar); doc != "" {
		meta["doc"] = doc
	}

	seen[id] = true
	startLine := def.StartLine + 1
	endLine := def.EndLine + 1
	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID: id, Kind: kind, Name: name,
		FilePath: filePath, StartLine: startLine, EndLine: endLine,
		Language: "kotlin",
		Meta:     meta,
	})
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: id, Kind: basetypes.EdgeDefines, FilePath: filePath, Line: startLine,
	})
	emitKotlinAnnotationEdges(kotlinCollectAnnotations(def.Node, src), id, filePath, result, annotationSeen)
	emitKotlinGenericParamNodes(id, def.Node, src, filePath, startLine, result)
	// Extract extends/implements edges: class Child : Parent(), Interface
	e.extractKotlinExtends(def.Node, src, filePath, id, result)

	if enumBody == nil {
		return
	}
	for i := 0; i < int(enumBody.ChildCount()); i++ {
		entry := enumBody.Child(i)
		if entry == nil || entry.Type() != "enum_entry" {
			continue
		}
		var entryName string
		for j := 0; j < int(entry.ChildCount()); j++ {
			ch := entry.Child(j)
			if ch != nil && ch.Type() == "simple_identifier" {
				entryName = ch.Content(src)
				break
			}
		}
		if entryName == "" {
			continue
		}
		entryID := id + "." + entryName
		entryStart := int(entry.StartPoint().Row) + 1
		entryEnd := int(entry.EndPoint().Row) + 1
		result.Nodes = append(result.Nodes, &basetypes.Node{
			ID: entryID, Kind: basetypes.KindEnumMember, Name: entryName,
			FilePath: filePath, StartLine: entryStart, EndLine: entryEnd,
			Language: "kotlin",
			Meta:     map[string]any{"receiver": name, "enum": id},
		})
		result.Edges = append(result.Edges, &basetypes.Edge{
			From: entryID, To: id, Kind: basetypes.EdgeMemberOf,
			FilePath: filePath, Line: entryStart,
		})
	}
}

func (e *KotlinExtractor) emitObject(m prequery.QueryResult, filePath, fileID string, src []byte, result *basetypes.ExtractionResult, seen, annotationSeen map[string]bool) {
	name := m.Captures["obj.name"].Text
	def := m.Captures["obj.def"]
	id := filePath + "::" + name
	if seen[id] {
		return
	}
	seen[id] = true
	meta := map[string]any{"visibility": kotlinVisibility(def.Node, src)}
	if doc := ExtractDocAbove(src, def.StartLine, DocLangBlockStar); doc != "" {
		meta["doc"] = doc
	}
	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID: id, Kind: basetypes.KindType, Name: name,
		FilePath: filePath, StartLine: def.StartLine + 1, EndLine: def.EndLine + 1,
		Language: "kotlin",
		Meta:     meta,
	})
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: id, Kind: basetypes.EdgeDefines, FilePath: filePath, Line: def.StartLine + 1,
	})
	emitKotlinAnnotationEdges(kotlinCollectAnnotations(def.Node, src), id, filePath, result, annotationSeen)
}

// extractKotlinExtends extracts extends/implements edges from Kotlin class definitions.
// Kotlin syntax: class Child : Parent(), Interface1, Interface2
func (e *KotlinExtractor) extractKotlinExtends(
	classNode *sitter.Node, src []byte,
	filePath string, classID string,
	result *basetypes.ExtractionResult,
) {
	if classNode == nil {
		return
	}

	// In tree-sitter Kotlin, each delegation_specifier is a direct child of class_declaration
	// after the colon. Collect all delegation_specifier children.
	for i := 0; i < int(classNode.ChildCount()); i++ {
		child := classNode.Child(i)
		if child == nil {
			continue
		}
		if child.Type() == "delegation_specifier" {
			typeName := extractKotlinDelegationType(child, src)
			if typeName == "" {
				continue
			}

			parentID := filePath + "::" + typeName
			if !isKotlinNodeDefined(result, parentID) {
				parentID = "unresolved::" + typeName
			}

			line := int(child.StartPoint().Row) + 1
			result.Edges = append(result.Edges, &basetypes.Edge{
				From:     classID,
				To:       parentID,
				Kind:     basetypes.EdgeExtends,
				FilePath: filePath,
				Line:     line,
			})
		}
	}
}

// extractKotlinDelegationType extracts the type name from a delegation_specifier node.
// delegation_specifier → constructor_invocation → user_type → type_identifier
// or delegation_specifier → user_type → type_identifier (for interfaces)
func extractKotlinDelegationType(node *sitter.Node, src []byte) string {
	if node == nil {
		return ""
	}

	// Walk down to find the type_identifier
	// constructor_invocation → user_type → type_identifier
	// or user_type → type_identifier
	for i := 0; i < int(node.ChildCount()); i++ {
		child := node.Child(i)
		if child == nil {
			continue
		}
		switch child.Type() {
		case "constructor_invocation":
			// constructor_invocation → user_type → type_identifier
			for j := 0; j < int(child.ChildCount()); j++ {
				sub := child.Child(j)
				if sub != nil && sub.Type() == "user_type" {
					return extractTypeIdentifier(sub, src)
				}
			}
		case "user_type":
			return extractTypeIdentifier(child, src)
		case "type_identifier":
			return child.Content(src)
		}
	}
	return ""
}

// extractTypeIdentifier extracts the last identifier from a user_type (handles qualified types like pkg.Type)
func extractTypeIdentifier(node *sitter.Node, src []byte) string {
	if node == nil {
		return ""
	}
	// Get the last type_identifier child
	var lastID string
	for i := 0; i < int(node.ChildCount()); i++ {
		child := node.Child(i)
		if child != nil && child.Type() == "type_identifier" {
			lastID = child.Content(src)
		}
	}
	if lastID != "" {
		return lastID
	}
	// Fallback: use the whole content
	return strings.TrimSpace(node.Content(src))
}

// isKotlinNodeDefined checks if a node ID is already defined in the result
func isKotlinNodeDefined(result *basetypes.ExtractionResult, nodeID string) bool {
	for _, node := range result.Nodes {
		if node.ID == nodeID {
			return true
		}
	}
	return false
}

// emitFunction classifies each function_declaration by its enclosing
// container — a direct child of class_body whose grandparent is a
// class_declaration emits as a class method; class_body of an
// object_declaration emits as an object method; anything else is a
// top-level (free) function. This mirrors the legacy nested
// kotlinQClassMethod / kotlinQObjectMethod pair plus the
// kotlinQFunction fallback's per-line dedupe.
func (e *KotlinExtractor) emitFunction(m prequery.QueryResult, filePath, fileID string, src []byte, result *basetypes.ExtractionResult, seen, annotationSeen map[string]bool) {
	name := m.Captures["func.name"].Text
	def := m.Captures["func.def"]
	startLine1 := def.StartLine + 1
	endLine1 := def.EndLine + 1

	doc := ExtractDocAbove(src, def.StartLine, DocLangBlockStar)
	visibility := kotlinVisibility(def.Node, src)
	isAsync, kmpRole := kotlinModifierFlags(def.Node, src)

	ownerInfo := kotlinResolveMemberOwner(def.Node, src)
	owner, ownerKind := ownerInfo.name, ownerInfo.kind
	if ownerKind == "" {
		// Extension function: `fun Receiver.name()` attributes to the receiver
		// type even though it is declared at the top level.
		if recv := kotlinExtensionReceiver(def.Node, src); recv != "" {
			owner, ownerKind = recv, "extension"
		}
	}
	if ownerKind != "" {
		id := filePath + "::" + owner + "." + name
		if seen[id] {
			id = filePath + "::" + owner + "." + name + "_L" + fmt.Sprint(startLine1)
		}
		if seen[id] {
			return
		}
		seen[id] = true
		meta := map[string]any{
			"receiver":   owner,
			"visibility": visibility,
		}
		kotlinStampModMeta(meta, isAsync, kmpRole)
		// Companion-object members dispatch on the TYPE (`Foo.create()`),
		// so the method is attributed to the enclosing class and flagged
		// static. Without this an agent can't see that the companion's
		// `create` is reachable via the class name.
		if ownerInfo.companion {
			meta["static"] = true
			meta["companion"] = true
			if ownerInfo.companionName != "" {
				meta["companion_name"] = ownerInfo.companionName
			}
		}
		if doc != "" {
			meta["doc"] = doc
		}
		if rt := extractKotlinReturnType(def.Node, src); rt != "" {
			meta["return_type"] = rt
		}
		result.Nodes = append(result.Nodes, &basetypes.Node{
			ID: id, Kind: basetypes.KindMethod, Name: name,
			FilePath: filePath, StartLine: startLine1, EndLine: endLine1,
			Language: "kotlin",
			Meta:     meta,
		})
		result.Edges = append(result.Edges, &basetypes.Edge{
			From: fileID, To: id, Kind: basetypes.EdgeDefines, FilePath: filePath, Line: startLine1,
		})
		ownerID := filePath + "::" + owner
		result.Edges = append(result.Edges, &basetypes.Edge{
			From: id, To: ownerID, Kind: basetypes.EdgeMemberOf, FilePath: filePath, Line: startLine1,
		})
		emitKotlinAnnotationEdges(kotlinCollectAnnotations(def.Node, src), id, filePath, result, annotationSeen)
		if body := kotlinFunctionBody(def.Node); body != nil {
			emitKotlinAsyncSpawns(id, body, src, filePath, result)
		}

		// Named companion: `companion object Factory { fun thing() }` is
		// callable as both `Foo.thing()` (handled above via the enclosing
		// owner) and `Foo.Factory.thing()`. Emit an alias method whose
		// receiver is `Foo.Factory` so the qualified call resolves too.
		if ownerInfo.companion && ownerInfo.companionName != "" {
			aliasRecv := owner + "." + ownerInfo.companionName
			aliasID := filePath + "::" + aliasRecv + "." + name
			if !seen[aliasID] {
				seen[aliasID] = true
				aliasMeta := map[string]any{
					"receiver":        aliasRecv,
					"visibility":      visibility,
					"static":          true,
					"companion":       true,
					"companion_name":  ownerInfo.companionName,
					"companion_alias": true,
				}
				if doc != "" {
					aliasMeta["doc"] = doc
				}
				if rt := extractKotlinReturnType(def.Node, src); rt != "" {
					aliasMeta["return_type"] = rt
				}
				result.Nodes = append(result.Nodes, &basetypes.Node{
					ID: aliasID, Kind: basetypes.KindMethod, Name: name,
					FilePath: filePath, StartLine: startLine1, EndLine: endLine1,
					Language: "kotlin",
					Meta:     aliasMeta,
				})
				result.Edges = append(result.Edges, &basetypes.Edge{
					From: aliasID, To: ownerID, Kind: basetypes.EdgeMemberOf, FilePath: filePath, Line: startLine1,
				})
			}
		}
		return
	}

	// Top-level (or nested-in-fn) — emit as KindFunction.
	id := filePath + "::" + name
	if seen[id] {
		id = filePath + "::" + name + "_L" + fmt.Sprint(startLine1)
	}
	if seen[id] {
		return
	}
	seen[id] = true
	meta := map[string]any{"visibility": visibility}
	kotlinStampModMeta(meta, isAsync, kmpRole)
	if doc != "" {
		meta["doc"] = doc
	}
	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID: id, Kind: basetypes.KindFunction, Name: name,
		FilePath: filePath, StartLine: startLine1, EndLine: endLine1,
		Language: "kotlin",
		Meta:     meta,
	})
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: id, Kind: basetypes.EdgeDefines, FilePath: filePath, Line: startLine1,
	})
	emitKotlinAnnotationEdges(kotlinCollectAnnotations(def.Node, src), id, filePath, result, annotationSeen)
	if body := kotlinFunctionBody(def.Node); body != nil {
		emitKotlinAsyncSpawns(id, body, src, filePath, result)
	}
}

// kotlinCollectAnnotations walks a Kotlin declaration's modifiers
// child for annotation nodes and returns the bare annotation names
// plus their args (typically `(...)` text after the annotation name).
func kotlinCollectAnnotations(decl *sitter.Node, src []byte) []javaAnnotation {
	if decl == nil {
		return nil
	}
	var out []javaAnnotation
	for i := 0; i < int(decl.ChildCount()); i++ {
		c := decl.Child(i)
		if c == nil || c.Type() != "modifiers" {
			continue
		}
		for j := 0; j < int(c.ChildCount()); j++ {
			ann := c.Child(j)
			if ann == nil {
				continue
			}
			// Kotlin grammar exposes annotations as `annotation`
			// children containing a `user_type` (the name) and an
			// optional `value_arguments` (the parens).
			if ann.Type() != "annotation" {
				continue
			}
			var name, args string
			line := int(ann.StartPoint().Row) + 1
			for k := 0; k < int(ann.ChildCount()); k++ {
				inner := ann.Child(k)
				if inner == nil {
					continue
				}
				switch inner.Type() {
				case "user_type", "constructor_invocation":
					if name == "" {
						name = strings.TrimSpace(inner.Content(src))
					}
				case "value_arguments":
					txt := inner.Content(src)
					if len(txt) >= 2 && txt[0] == '(' && txt[len(txt)-1] == ')' {
						txt = txt[1 : len(txt)-1]
					}
					args = txt
				}
			}
			if name == "" {
				continue
			}
			// strip a "()" suffix that the grammar may wrap into the user_type.
			if idx := strings.Index(name, "("); idx >= 0 {
				if args == "" {
					args = strings.TrimSuffix(name[idx+1:], ")")
				}
				name = name[:idx]
			}
			out = append(out, javaAnnotation{name: strings.TrimSpace(name), args: args, line: line})
		}
	}
	return out
}

func emitKotlinAnnotationEdges(anns []javaAnnotation, fromID, filePath string, result *basetypes.ExtractionResult, seen map[string]bool) {
	for _, a := range anns {
		if a.name == "" {
			continue
		}
		EmitAnnotationEdge(fromID, "kotlin", a.name, a.args, filePath, a.line, result, seen)
	}
}

// kotlinVisibility scans a declaration's modifiers child for a
// visibility modifier. Kotlin's default visibility is "public" when
// none is declared (different from Java's package-private default).
func kotlinVisibility(decl *sitter.Node, src []byte) string {
	if decl == nil {
		return VisibilityPublic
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
			if tok.Type() != "visibility_modifier" {
				continue
			}
			switch strings.TrimSpace(tok.Content(src)) {
			case "public", "open":
				return VisibilityPublic
			case "private":
				return VisibilityPrivate
			case "protected":
				return VisibilityProtected
			case "internal":
				return VisibilityInternal
			}
		}
	}
	return VisibilityPublic
}

// kotlinModifierFlags scans a declaration's modifiers for the suspend
// (coroutine) and expect/actual (Kotlin Multiplatform) keywords.
func kotlinModifierFlags(decl *sitter.Node, src []byte) (isAsync bool, kmpRole string) {
	if decl == nil {
		return false, ""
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
			switch strings.TrimSpace(tok.Content(src)) {
			case "suspend":
				isAsync = true
			case "expect":
				kmpRole = "expect"
			case "actual":
				kmpRole = "actual"
			}
		}
	}
	return isAsync, kmpRole
}

// kotlinStampModMeta records the async and Kotlin-Multiplatform role flags on a
// declaration node's Meta.
func kotlinStampModMeta(meta map[string]any, isAsync bool, kmpRole string) {
	if isAsync {
		meta["is_async"] = true
	}
	if kmpRole != "" {
		meta["kmp_role"] = kmpRole
	}
}

// kotlinExtensionReceiver returns the receiver type of an extension function
// (`fun Foo.bar()` -> "Foo"), or "" when fn is not an extension. A leading
// type-parameter list and the receiver's own generic arguments are stripped, and
// a dotted receiver is reduced to its last segment.
func kotlinExtensionReceiver(fn *sitter.Node, src []byte) string {
	if fn == nil {
		return ""
	}
	header := fn.Content(src)
	fi := strings.Index(header, "fun ")
	if fi < 0 {
		return ""
	}
	header = strings.TrimSpace(header[fi+4:])
	if strings.HasPrefix(header, "<") {
		if i := strings.IndexByte(header, '>'); i >= 0 {
			header = strings.TrimSpace(header[i+1:])
		}
	}
	if p := strings.IndexByte(header, '('); p >= 0 {
		header = header[:p]
	}
	header = strings.TrimSpace(header)
	dot := strings.LastIndexByte(header, '.')
	if dot < 0 {
		return ""
	}
	recv := strings.TrimSpace(header[:dot])
	if i := strings.IndexByte(recv, '<'); i >= 0 {
		recv = recv[:i]
	}
	if i := strings.LastIndexByte(recv, '.'); i >= 0 {
		recv = recv[i+1:]
	}
	return strings.TrimSpace(recv)
}

func (e *KotlinExtractor) emitImport(m prequery.QueryResult, filePath, fileID string, result *basetypes.ExtractionResult) {
	path := m.Captures["import.path"]
	importPath := strings.ReplaceAll(path.Text, ".", "/")
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: "unresolved::import::" + importPath,
		Kind: basetypes.EdgeImports, FilePath: filePath, Line: path.StartLine + 1,
	})
}
