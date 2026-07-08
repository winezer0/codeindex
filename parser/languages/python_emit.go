package languages

import (
	"strings"

	"github.com/winezer0/codeindex/parser/basetypes"
	"github.com/winezer0/codeindex/parser/prequery"
	sitter "github.com/winezer0/codeindex/parser/tsitter"
)

// --- Per-match emit helpers -----------------------------------------

// emitFunction handles every function_definition. Strict parent check
// (function → block → class_definition) mirrors the legacy nested
// pyQClassMethod pattern: only direct children of a class body emit as
// receiver-qualified methods. Decorated methods (wrapped in
// decorated_definition) and nested functions land in the free-function
// bucket — same as the legacy code.
func (e *PythonExtractor) emitFunction(m prequery.QueryResult, filePath, fileID string, src []byte, result *basetypes.ExtractionResult, seen, annotationSeen map[string]bool) {
	name := m.Captures["func.name"].Text
	def := m.Captures["func.def"]
	startLine1 := def.StartLine + 1

	doc := pyDocstringFromDef(def.Node, src)
	visibility := VisibilityByUnderscore(name)
	decorators := pyDecoratorNodes(def.Node)
	complexity, cognitive, loopDepth := 0, 0, 0
	if def.Node != nil {
		if body := def.Node.ChildByFieldName("body"); body != nil {
			complexity, cognitive, loopDepth = BodyComplexityMetrics(body, "python")
		}
	}

	className := pyDirectClassParent(def.Node, src)
	if className != "" {
		id, ok := disambiguateID(seen, filePath+"::"+className+"."+name, startLine1)
		if !ok {
			return
		}
		node := &basetypes.Node{
			ID: id, Kind: basetypes.KindMethod, Name: name,
			FilePath: filePath, StartLine: startLine1, EndLine: def.EndLine + 1,
			Language: "python", Meta: map[string]any{
				"receiver":   className,
				"signature":  "def " + name + "(...)",
				"visibility": visibility,
			},
		}
		if doc != "" {
			node.Meta["doc"] = doc
		}
		ApplyComplexityMeta(node.Meta, complexity, cognitive, loopDepth)
		if def.Node != nil {
			if rt := extractPyReturnType(def.Node, src); rt != "" {
				node.Meta["return_type"] = rt
			}
		}
		result.Nodes = append(result.Nodes, node)
		result.Edges = append(result.Edges, &basetypes.Edge{
			From: fileID, To: id, Kind: basetypes.EdgeDefines, FilePath: filePath, Line: startLine1,
		})
		typeID := filePath + "::" + className
		result.Edges = append(result.Edges, &basetypes.Edge{
			From: id, To: typeID, Kind: basetypes.EdgeMemberOf, FilePath: filePath, Line: startLine1,
		})
		emitPyAnnotationEdges(decorators, id, filePath, src, result, annotationSeen)
		emitPyThrowsEdges(def.Node, src, id, filePath, startLine1, result)
		emitPyFunctionShape(id, def.Node, src, filePath, startLine1, result)
		return
	}

	// Free function (top-level or nested in another function).
	id, ok := disambiguateID(seen, filePath+"::"+name, startLine1)
	if !ok {
		return
	}
	meta := map[string]any{
		"signature":  "def " + name + "(...)",
		"visibility": visibility,
	}
	if doc != "" {
		meta["doc"] = doc
	}
	ApplyComplexityMeta(meta, complexity, cognitive, loopDepth)
	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID: id, Kind: basetypes.KindFunction, Name: name,
		FilePath: filePath, StartLine: startLine1, EndLine: def.EndLine + 1,
		Language: "python", Meta: meta,
	})
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: id, Kind: basetypes.EdgeDefines, FilePath: filePath, Line: startLine1,
	})
	emitPyAnnotationEdges(decorators, id, filePath, src, result, annotationSeen)
	emitPyThrowsEdges(def.Node, src, id, filePath, startLine1, result)
	emitPyFunctionShape(id, def.Node, src, filePath, startLine1, result)
}

// emitPyThrowsEdges walks a function/method body for raise_statement
// nodes and emits an EdgeThrows per distinct exception name.
// `raise SomeError` and `raise SomeError("...")` both surface; bare
// `raise` (re-raise) is skipped because there's no specific type.
// `Origin: ASTInferred` because Python doesn't enforce a checked-
// exception contract — the body scan is a best-effort summary, not
// a proof of every exception that can propagate.
func emitPyThrowsEdges(funcNode *sitter.Node, src []byte, fromID, filePath string, fromLine int, result *basetypes.ExtractionResult) {
	if funcNode == nil {
		return
	}
	body := funcNode.ChildByFieldName("body")
	if body == nil {
		return
	}
	seen := map[string]bool{}
	pyWalkRaises(body, src, fromID, filePath, fromLine, seen, result)
}

func pyWalkRaises(node *sitter.Node, src []byte, fromID, filePath string, fromLine int, seen map[string]bool, result *basetypes.ExtractionResult) {
	if node == nil {
		return
	}
	if node.Type() == "raise_statement" {
		name := pyRaiseExceptionName(node, src)
		if name != "" && !seen[name] {
			seen[name] = true
			result.Edges = append(result.Edges, &basetypes.Edge{
				From:     fromID,
				To:       "unresolved::" + name,
				Kind:     basetypes.EdgeThrows,
				FilePath: filePath,
				Line:     int(node.StartPoint().Row) + 1,
				Origin:   basetypes.OriginASTInferred,
			})
		}
		return
	}
	for i := 0; i < int(node.NamedChildCount()); i++ {
		c := node.NamedChild(i)
		// Don't descend into nested function/class bodies — their raises
		// belong to those functions, not to us.
		if c == nil {
			continue
		}
		if c.Type() == "function_definition" || c.Type() == "class_definition" || c.Type() == "decorated_definition" || c.Type() == "lambda" {
			continue
		}
		pyWalkRaises(c, src, fromID, filePath, fromLine, seen, result)
	}
}

// pyRaiseExceptionName returns the exception type name from a
// raise_statement. Handles `raise X`, `raise X("msg")`, `raise X(...)`,
// and chained `raise X from Y` (we record X). Returns "" for bare
// `raise` (re-raise).
func pyRaiseExceptionName(raise *sitter.Node, src []byte) string {
	for i := 0; i < int(raise.NamedChildCount()); i++ {
		c := raise.NamedChild(i)
		if c == nil {
			continue
		}
		switch c.Type() {
		case "identifier":
			return c.Content(src)
		case "attribute":
			// e.g. errors.MyError → take the trailing attribute name.
			text := c.Content(src)
			if i := strings.LastIndex(text, "."); i >= 0 {
				return strings.TrimSpace(text[i+1:])
			}
			return strings.TrimSpace(text)
		case "call":
			fn := c.ChildByFieldName("function")
			if fn == nil {
				continue
			}
			text := fn.Content(src)
			if i := strings.LastIndex(text, "."); i >= 0 {
				return strings.TrimSpace(text[i+1:])
			}
			return strings.TrimSpace(text)
		}
	}
	return ""
}

func (e *PythonExtractor) emitClass(m prequery.QueryResult, filePath, fileID string, src []byte, result *basetypes.ExtractionResult, seen, annotationSeen map[string]bool) {
	name := m.Captures["class.name"].Text
	def := m.Captures["class.def"]
	id := filePath + "::" + name
	decorators := pyDecoratorNodes(def.Node)
	if seen[id] {
		emitPyAnnotationEdges(decorators, id, filePath, src, result, annotationSeen)
		return
	}
	seen[id] = true
	meta := map[string]any{"visibility": VisibilityByUnderscore(name)}
	if doc := pyDocstringFromDef(def.Node, src); doc != "" {
		meta["doc"] = doc
	}
	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID: id, Kind: basetypes.KindType, Name: name,
		FilePath: filePath, StartLine: def.StartLine + 1, EndLine: def.EndLine + 1,
		Language: "python",
		Meta:     meta,
	})
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: id, Kind: basetypes.EdgeDefines, FilePath: filePath, Line: def.StartLine + 1,
	})
	emitPyAnnotationEdges(decorators, id, filePath, src, result, annotationSeen)
	// PEP-695 generic class declarations (`class Foo[T]:`) carry a
	// `type_parameters` child same as functions; reuse the helper.
	emitPyGenericParamNodes(id, def.Node, src, filePath, def.StartLine+1, result)
	// ORM model attribution: emit EdgeModelsTable when the class
	// inherits from a known ORM base (SQLAlchemy / Django).
	detectPythonORMModel(def.Node, src, id, name, filePath, result)
	// Extract extends edges: class Child(Parent1, Parent2)
	e.extractPythonExtends(def.Node, src, filePath, id, result)
}

// extractPythonExtends extracts extends edges from Python class definitions.
// Python syntax: class Child(Parent1, Parent2):
func (e *PythonExtractor) extractPythonExtends(
	classNode *sitter.Node, src []byte,
	filePath string, classID string,
	result *basetypes.ExtractionResult,
) {
	if classNode == nil {
		return
	}

	// In tree-sitter Python, superclasses are in the "superclasses" field
	// of class_definition, or as arguments in the first parenthesis group
	superclasses := classNode.ChildByFieldName("superclasses")
	if superclasses == nil {
		// Try to find argument_list as alternative
		for i := 0; i < int(classNode.ChildCount()); i++ {
			child := classNode.Child(i)
			if child != nil && child.Type() == "argument_list" {
				superclasses = child
				break
			}
		}
	}
	if superclasses == nil {
		return
	}

	// Extract all superclass names
	for i := 0; i < int(superclasses.NamedChildCount()); i++ {
		child := superclasses.NamedChild(i)
		if child == nil {
			continue
		}

		// Get the class name from identifier or attribute
		var parentName string
		switch child.Type() {
		case "identifier":
			parentName = child.Content(src)
		case "attribute":
			// e.g., module.ClassName - extract the last part
			text := child.Content(src)
			if idx := strings.LastIndex(text, "."); idx >= 0 {
				parentName = text[idx+1:]
			} else {
				parentName = text
			}
		default:
			continue
		}

		if parentName == "" {
			continue
		}

		// Create extends edge
		parentID := filePath + "::" + parentName
		if !isPythonNodeDefined(result, parentID) {
			parentID = "unresolved::" + parentName
		}

		line := int(classNode.StartPoint().Row) + 1
		result.Edges = append(result.Edges, &basetypes.Edge{
			From:     classID,
			To:       parentID,
			Kind:     basetypes.EdgeExtends,
			FilePath: filePath,
			Line:     line,
		})
	}
}

// isPythonNodeDefined checks if a node ID is already defined in the result
func isPythonNodeDefined(result *basetypes.ExtractionResult, nodeID string) bool {
	for _, node := range result.Nodes {
		if node.ID == nodeID {
			return true
		}
	}
	return false
}

// pyDecoratorNodes returns the `decorator` AST nodes attached to a
// function_definition or class_definition. In tree-sitter Python the
// decorators wrap the def in a `decorated_definition` parent —
// children of that parent that come before the def are the decorators.
func pyDecoratorNodes(defNode *sitter.Node) []*sitter.Node {
	if defNode == nil {
		return nil
	}
	parent := defNode.Parent()
	if parent == nil || parent.Type() != "decorated_definition" {
		return nil
	}
	var out []*sitter.Node
	for i := 0; i < int(parent.ChildCount()); i++ {
		c := parent.Child(i)
		if c != nil && c.Type() == "decorator" {
			out = append(out, c)
		}
	}
	return out
}

// emitPyAnnotationEdges emits an EdgeAnnotated edge per decorator node
// applied to the function/class identified by `fromID`. The decorator
// expression after the `@` is taken as-is; identifier-only decorators
// (`@deprecated`) and call decorators (`@app.route("/x")`) both map
// to the bare callable name.
func emitPyAnnotationEdges(decorators []*sitter.Node, fromID, filePath string, src []byte, result *basetypes.ExtractionResult, seen map[string]bool) {
	for _, dec := range decorators {
		name, args := pyDecoratorNameAndArgs(dec, src)
		if name == "" {
			continue
		}
		EmitAnnotationEdge(fromID, "python", name, args, filePath, int(dec.StartPoint().Row)+1, result, seen)
	}
}

// pyDecoratorNameAndArgs reads a `decorator` AST node. Tree-sitter
// Python wraps the post-`@` expression as the named child — typically
// `identifier`, `attribute`, or `call`.
func pyDecoratorNameAndArgs(dec *sitter.Node, src []byte) (string, string) {
	if dec == nil {
		return "", ""
	}
	for i := 0; i < int(dec.NamedChildCount()); i++ {
		c := dec.NamedChild(i)
		if c == nil {
			continue
		}
		switch c.Type() {
		case "identifier", "attribute", "dotted_name":
			return c.Content(src), ""
		case "call":
			fn := c.ChildByFieldName("function")
			args := c.ChildByFieldName("arguments")
			name := ""
			if fn != nil {
				name = fn.Content(src)
			}
			argText := ""
			if args != nil {
				argText = args.Content(src)
				if len(argText) >= 2 && argText[0] == '(' && argText[len(argText)-1] == ')' {
					argText = argText[1 : len(argText)-1]
				}
			}
			return name, argText
		}
	}
	return "", ""
}

// pyDocstringFromDef returns the docstring of a function_definition or
// class_definition node — the first string literal in the body block —
// or "" when none is present. Returns "" for nil nodes.
func pyDocstringFromDef(defNode *sitter.Node, src []byte) string {
	if defNode == nil {
		return ""
	}
	body := defNode.ChildByFieldName("body")
	if body == nil {
		return ""
	}
	for i := 0; i < int(body.NamedChildCount()); i++ {
		stmt := body.NamedChild(i)
		if stmt == nil {
			continue
		}
		if stmt.Type() != "expression_statement" {
			return ""
		}
		// Walk into expression_statement to find a string literal.
		for j := 0; j < int(stmt.NamedChildCount()); j++ {
			c := stmt.NamedChild(j)
			if c == nil {
				continue
			}
			if c.Type() == "string" {
				return ExtractPyDocstring(c.Content(src))
			}
		}
		return ""
	}
	return ""
}

// emitImport handles `import os`, `import os.path`, `import numpy as np`.
// Walks the import_statement node to populate the alias→module map used
// by attribute-call classification.
func (e *PythonExtractor) emitImport(m prequery.QueryResult, filePath, fileID string, src []byte, result *basetypes.ExtractionResult, imports map[string]string) {
	name := m.Captures["import.name"]
	pyEmitImportNode(filePath, fileID, name.Text, "", name.StartLine+1, result)
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: "unresolved::import::" + name.Text,
		Kind: basetypes.EdgeImports, FilePath: filePath, Line: name.StartLine + 1,
	})
	def, ok := m.Captures["import.def"]
	if !ok || def.Node == nil {
		return
	}
	stmt := def.Node
	for i := 0; i < int(stmt.NamedChildCount()); i++ {
		child := stmt.NamedChild(i)
		switch child.Type() {
		case "dotted_name":
			dotted := child.Content(src)
			alias := dotted
			if j := strings.Index(dotted, "."); j >= 0 {
				alias = dotted[:j] // `import os.path` binds `os`
			}
			imports[alias] = dotted
		case "aliased_import":
			var modulePath, alias string
			for j := 0; j < int(child.NamedChildCount()); j++ {
				cc := child.NamedChild(j)
				switch cc.Type() {
				case "dotted_name":
					modulePath = cc.Content(src)
				case "identifier":
					alias = cc.Content(src)
				}
			}
			if alias != "" && modulePath != "" {
				imports[alias] = modulePath
			}
		}
	}
}

// emitImportFrom handles `from X import Y`, `from X import Y as Z`, and
// `from X import Y, Z`. Each imported name is registered in the per-
// file alias map so attribute-style calls (`Y(...)`) — and any later
// `Z(...)` aliases — resolve through `lookupPyImport` to the right
// dotted module path. Without this, every `from`-imported name fell
// through to the bare-call branch and never attributed to its module.
func (e *PythonExtractor) emitImportFrom(m prequery.QueryResult, filePath, fileID string, src []byte, result *basetypes.ExtractionResult, imports map[string]string) {
	mod := m.Captures["import.module"]
	pyEmitImportNode(filePath, fileID, mod.Text, "", mod.StartLine+1, result)
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: "unresolved::import::" + mod.Text,
		Kind: basetypes.EdgeImports, FilePath: filePath, Line: mod.StartLine + 1,
	})

	def, ok := m.Captures["importfrom.def"]
	if !ok || def.Node == nil {
		return
	}
	stmt := def.Node
	// Walk the statement's named children. The module is the first
	// `dotted_name` (already captured); subsequent `dotted_name`
	// children are imported names. `aliased_import` children carry
	// the optional `as <alias>`. `wildcard_import` (`from X import *`)
	// is intentionally skipped — there's no specific name to bind.
	moduleSeen := false
	for i := 0; i < int(stmt.NamedChildCount()); i++ {
		child := stmt.NamedChild(i)
		switch child.Type() {
		case "dotted_name":
			if !moduleSeen {
				moduleSeen = true
				continue
			}
			name := child.Content(src)
			if name == "" {
				continue
			}
			imports[name] = mod.Text + "." + name
		case "aliased_import":
			var importedName, alias string
			for j := 0; j < int(child.NamedChildCount()); j++ {
				cc := child.NamedChild(j)
				switch cc.Type() {
				case "dotted_name":
					importedName = cc.Content(src)
				case "identifier":
					alias = cc.Content(src)
				}
			}
			if importedName == "" || alias == "" {
				continue
			}
			imports[alias] = mod.Text + "." + importedName
		}
	}
}

// emitImportFromRelative handles `from . import foo`, `from .sub import
// bar`, `from ..pkg.deep import x` shapes whose `module_name` is a
// `relative_import` rather than a `dotted_name`. Without this branch the
// parser silently dropped every relative import, leaving the graph
// blind to in-project package edges.
//
// The handler maps the relative reference to a project-rooted file-path
// stem so the resolver post-pass `resolveRelativeImports` can land the
// edge on the actual `KindFile` node. Imported names are bound in the
// per-file alias map with a `pyrel::<stem>` marker; the call-resolution
// loop in Extract recognises that shape and emits dataflow edges that
// the post-pass also rewrites onto internal file symbols.
func (e *PythonExtractor) emitImportFromRelative(m prequery.QueryResult, filePath, fileID string, src []byte, result *basetypes.ExtractionResult, _ map[string]string) {
	relCap := m.Captures["importfrom.rel"]
	if relCap.Node == nil {
		return
	}
	relNode := relCap.Node
	dots := 0
	modPath := ""
	for i := 0; i < int(relNode.NamedChildCount()); i++ {
		child := relNode.NamedChild(i)
		switch child.Type() {
		case "import_prefix":
			dots += strings.Count(child.Content(src), ".")
		case "dotted_name":
			modPath = child.Content(src)
		}
	}
	// Some grammar versions place the dot prefix in unnamed children;
	// scan all children for `.` tokens when the named-child walk yields
	// zero dots so we don't silently drop `from . import x`.
	if dots == 0 {
		for i := 0; i < int(relNode.ChildCount()); i++ {
			child := relNode.Child(i)
			if child.Type() == "." {
				dots++
			}
		}
	}
	if dots == 0 {
		return
	}

	stem := pyResolveRelativeStem(filePath, dots, modPath)
	if stem == "" {
		return
	}
	importLine := int(relNode.StartPoint().Row) + 1

	// When the relative import names a module (`from .util import a`),
	// emit one EdgeImports edge to the module stem — the imported
	// names live inside that module. When the dot prefix carries no
	// module name (`from . import util`), each imported NAME is itself
	// a submodule of the current package, so emit one edge per name
	// targeting `<stem>/<name>`. This is the same shape the absolute
	// `from numpy import array` path uses (one import edge to the
	// originating module) — the only difference is that for `from .
	// import X` the module name comes from the import list.
	if modPath != "" {
		pyEmitImportNode(filePath, fileID, modPath, "", importLine, result)
		result.Edges = append(result.Edges, &basetypes.Edge{
			From: fileID, To: "unresolved::pyrel::" + stem,
			Kind: basetypes.EdgeImports, FilePath: filePath, Line: importLine,
		})
	}

	def, ok := m.Captures["importfrom_rel.def"]
	if !ok || def.Node == nil {
		return
	}
	stmt := def.Node
	moduleSeen := false
	emittedSub := map[string]bool{}
	emitSubmodule := func(name, alias string) {
		if modPath != "" || name == "" {
			return
		}
		subStem := stem + "/" + name
		if emittedSub[subStem] {
			return
		}
		emittedSub[subStem] = true
		pyEmitImportNode(filePath, fileID, name, alias, importLine, result)
		result.Edges = append(result.Edges, &basetypes.Edge{
			From: fileID, To: "unresolved::pyrel::" + subStem,
			Kind: basetypes.EdgeImports, FilePath: filePath, Line: importLine,
		})
	}
	for i := 0; i < int(stmt.NamedChildCount()); i++ {
		child := stmt.NamedChild(i)
		switch child.Type() {
		case "relative_import":
			moduleSeen = true
			continue
		case "dotted_name":
			if !moduleSeen {
				moduleSeen = true
				continue
			}
			name := child.Content(src)
			emitSubmodule(name, "")
		case "aliased_import":
			var importedName, alias string
			for j := 0; j < int(child.NamedChildCount()); j++ {
				cc := child.NamedChild(j)
				switch cc.Type() {
				case "dotted_name":
					importedName = cc.Content(src)
				case "identifier":
					alias = cc.Content(src)
				}
			}
			emitSubmodule(importedName, alias)
		}
	}
}

// pyResolveRelativeStem maps a (filePath, dotCount, modPath) triple to
// the project-rooted file-path stem the import targets. Returns "" when
// the dot prefix would walk to or above the repo root — CPython raises
// ImportError on the same shape, so we refuse rather than invent a
// project-root pseudo-package.
//
//	pyResolveRelativeStem("app/main.py", 1, "")        → "app"
//	pyResolveRelativeStem("app/main.py", 1, "util")    → "app/util"
//	pyResolveRelativeStem("app/sub/x.py", 2, "parent") → "app/parent"
//	pyResolveRelativeStem("app/sub/x.py", 3, "y")      → "" (above root)
//	pyResolveRelativeStem("main.py", 1, "x")           → "" (no package)
func pyResolveRelativeStem(filePath string, dots int, modPath string) string {
	if dots <= 0 || filePath == "" {
		return ""
	}
	dir := ""
	if i := strings.LastIndex(filePath, "/"); i >= 0 {
		dir = filePath[:i]
	}
	levels := 0
	if dir != "" {
		levels = strings.Count(dir, "/") + 1
	}
	// `dots-1` is the number of parent-package walks. Walking to or
	// past `levels` means we'd land at (or above) the implicit repo
	// root with no real package — refuse rather than fabricate one.
	if dots-1 >= levels {
		return ""
	}
	for i := 1; i < dots; i++ {
		if j := strings.LastIndex(dir, "/"); j >= 0 {
			dir = dir[:j]
		} else {
			dir = ""
		}
	}
	if modPath == "" {
		return dir
	}
	suffix := strings.ReplaceAll(modPath, ".", "/")
	if dir == "" {
		return suffix
	}
	return dir + "/" + suffix
}

// pyEmitImportNode appends a KindImport node + Defines edge for a
// Python `import X` or `from X import …` statement. is_external is
// true when the path doesn't begin with a relative prefix and isn't
// in the small stdlib whitelist — close enough for routing UX while
// being trivially cheap.
func pyEmitImportNode(filePath, fileID, importPath, alias string, line int, result *basetypes.ExtractionResult) {
	if importPath == "" {
		return
	}
	importNodeID := filePath + "::import::" + importPath
	meta := map[string]any{
		"path":        importPath,
		"is_external": isExternalPyImport(importPath),
	}
	if alias != "" {
		meta["alias"] = alias
	}
	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID:        importNodeID,
		Kind:      basetypes.KindImport,
		Name:      pyImportDisplayName(importPath),
		FilePath:  filePath,
		StartLine: line,
		EndLine:   line,
		Language:  "python",
		Meta:      meta,
	})
	// File → import-node uses EdgeContains (the file contains an
	// import statement; it doesn't define the imported module).
	// GetFileSubGraph walks EdgeDefines ∪ EdgeContains to recover the
	// full file neighbourhood.
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: importNodeID,
		Kind: basetypes.EdgeContains, FilePath: filePath, Line: line,
	})
}

func isExternalPyImport(path string) bool {
	if path == "" || strings.HasPrefix(path, ".") {
		return false
	}
	// Best-effort stdlib check: a small whitelist of common stdlib
	// roots avoids tagging them as external. False negatives are
	// harmless (the agent can still query the import), false
	// positives would mislead "is this a third-party dep?" queries.
	first := path
	if i := strings.Index(path, "."); i >= 0 {
		first = path[:i]
	}
	switch first {
	case "os", "sys", "io", "re", "json", "math", "random", "time",
		"datetime", "collections", "itertools", "functools", "typing",
		"asyncio", "logging", "pathlib", "subprocess", "threading",
		"multiprocessing", "abc", "enum", "dataclasses", "contextlib",
		"copy", "tempfile", "shutil", "string", "struct", "hashlib",
		"unittest", "ast", "types", "warnings", "weakref", "inspect":
		return false
	}
	return true
}

func pyImportDisplayName(path string) string {
	if i := strings.LastIndex(path, "."); i >= 0 {
		return path[i+1:]
	}
	return path
}

func (e *PythonExtractor) emitTopLevelVar(m prequery.QueryResult, filePath, fileID string, result *basetypes.ExtractionResult, seen map[string]bool) {
	name := m.Captures["var.name"].Text
	def := m.Captures["var.def"]
	if def.Node == nil || def.Node.Parent() == nil || def.Node.Parent().Type() != "module" {
		return
	}
	id := filePath + "::" + name
	if seen[id] || strings.HasPrefix(name, "_") {
		return
	}
	seen[id] = true
	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID: id, Kind: basetypes.KindVariable, Name: name,
		FilePath: filePath, StartLine: def.StartLine + 1, EndLine: def.EndLine + 1,
		Language: "python",
	})
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: id, Kind: basetypes.EdgeDefines, FilePath: filePath, Line: def.StartLine + 1,
	})
}
