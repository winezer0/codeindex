package cfg

import (
	sitter "github.com/winezer0/codeindex/parser/tsitter"
	javalang "github.com/winezer0/codeindex/parser/tsitter/java"
)

// ---------------------------------------------------------------------------
// Java
// ---------------------------------------------------------------------------

var javaSpec = &langSpec{
	name:      "java",
	grammar:   javalang.GetLanguage,
	classWrap: true,
	funcKinds: map[string]bool{
		"method_declaration": true, "constructor_declaration": true,
	},
	identKinds: map[string]bool{"identifier": true},
	assigns: map[string]assignRule{
		"variable_declarator":   {lhsField: "name", mode: augNever},
		"assignment_expression": {lhsField: "left", mode: augIfOp},
		"resource":              {lhsField: "name", mode: augNever},
	},
	updates: map[string]updateRule{
		"update_expression": {},
	},
	skipFields: map[string]map[string]bool{
		"field_access":      {"field": true},
		"method_invocation": {"name": true},
		"method_reference":  {},
	},
	skipKinds: map[string]bool{
		"type_identifier": true, "integral_type": true, "floating_point_type": true,
		"boolean_type": true, "void_type": true, "generic_type": true,
		"annotation": true, "marker_annotation": true, "modifiers": true,
	},
	nestedFuncs: map[string]bool{
		"lambda_expression": true, "class_declaration": true, "anonymous_class_body": true,
	},
	patternContainers: map[string]bool{},
	paramSkipFields:   map[string]bool{"type": true, "dimensions": true},
	paramSkipKinds: map[string]bool{
		"type_identifier": true, "integral_type": true, "floating_point_type": true,
		"boolean_type": true, "generic_type": true, "annotation": true,
		"marker_annotation": true, "modifiers": true,
	},
	dispatch: javaDispatch,
}

func javaDispatch(b *builder, n *sitter.Node) bool {
	switch n.Type() {
	case "block":
		b.buildSeq(n)
	case "if_statement":
		b.buildIf(nil, n.ChildByFieldName("condition"),
			n.ChildByFieldName("consequence"), n.ChildByFieldName("alternative"))
	case "while_statement":
		b.buildLoop(loopParts{cond: n.ChildByFieldName("condition"), body: n.ChildByFieldName("body")})
	case "do_statement":
		b.buildLoop(loopParts{cond: n.ChildByFieldName("condition"), body: n.ChildByFieldName("body"), postTest: true})
	case "for_statement":
		b.buildLoop(loopParts{
			init:   n.ChildByFieldName("init"),
			cond:   n.ChildByFieldName("condition"),
			update: n.ChildByFieldName("update"),
			body:   n.ChildByFieldName("body"),
		})
	case "enhanced_for_statement":
		b.buildLoop(loopParts{headerStmt: n, headerStmtOnlyHeaderFields: true, body: n.ChildByFieldName("body")})
	case "switch_expression", "switch_statement":
		b.buildJsSwitch(n)
	case "try_statement", "try_with_resources_statement":
		p := tryParts{bodyNode: n.ChildByFieldName("body")}
		if res := n.ChildByFieldName("resources"); res != nil {
			b.ensureCur()
			b.addStmt(res, "with")
		}
		for i := 0; i < int(n.NamedChildCount()); i++ {
			c := n.NamedChild(i)
			if c == nil {
				continue
			}
			switch c.Type() {
			case "catch_clause":
				h := handlerPart{bodyNode: c.ChildByFieldName("body"), headerDefs: true}
				if fp := childOfType(c, "catch_formal_parameter"); fp != nil {
					h.headerNode = fp
				}
				p.handlers = append(p.handlers, h)
			case "finally_clause":
				p.finallyNode = childOfType(c, "block")
			}
		}
		b.buildTry(p)
	case "labeled_statement":
		// (identifier) ':' statement — no fields in this grammar.
		first := n.NamedChild(0)
		if first != nil && first.Type() == "identifier" {
			b.pendingLabel = first.Content(b.src)
		}
		for i := 1; i < int(n.NamedChildCount()); i++ {
			if c := n.NamedChild(i); c != nil {
				b.buildStmt(c)
			}
		}
		b.pendingLabel = ""
	case "break_statement":
		b.buildBreak(n, javaJumpLabel(n, b.src))
	case "continue_statement":
		b.buildContinue(n, javaJumpLabel(n, b.src))
	case "return_statement":
		b.buildReturn(n, "return", LabelReturn)
	case "throw_statement":
		b.buildReturn(n, "throw", LabelException)
	case "synchronized_statement":
		if l := n.ChildByFieldName("lock"); l != nil {
			b.ensureCur()
			b.addStmt(l, "")
		}
		if body := n.ChildByFieldName("body"); body != nil {
			b.buildStmt(body)
		}
	default:
		return false
	}
	return true
}

func javaJumpLabel(n *sitter.Node, src []byte) string {
	if c := n.NamedChild(0); c != nil && c.Type() == "identifier" {
		return c.Content(src)
	}
	return ""
}

// javaGroupIsDefault reports whether a Java case group carries the
// `default` label (a switch_label with no children).
func javaGroupIsDefault(c *sitter.Node) bool {
	for i := 0; i < int(c.NamedChildCount()); i++ {
		ch := c.NamedChild(i)
		if ch != nil && ch.Type() == "switch_label" && ch.NamedChildCount() == 0 {
			return true
		}
	}
	return false
}
