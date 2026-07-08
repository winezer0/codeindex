package cfg

import (
	sitter "github.com/winezer0/codeindex/parser/tsitter"
	"github.com/winezer0/codeindex/parser/tsitter/golang"
)

// ---------------------------------------------------------------------------
// Go
// ---------------------------------------------------------------------------

var goSpec = &langSpec{
	name:    "go",
	grammar: golang.GetLanguage,
	funcKinds: map[string]bool{
		"function_declaration": true, "method_declaration": true, "func_literal": true,
	},
	identKinds: map[string]bool{"identifier": true},
	assigns: map[string]assignRule{
		"short_var_declaration": {lhsField: "left", mode: augNever},
		"assignment_statement":  {lhsField: "left", mode: augIfOp},
		"var_spec":              {lhsField: "name", mode: augNever},
		"const_spec":            {lhsField: "name", mode: augNever},
		"range_clause":          {lhsField: "left", mode: augNever},
		"receive_statement":     {lhsField: "left", mode: augNever},
	},
	updates: map[string]updateRule{
		"inc_statement": {}, "dec_statement": {},
	},
	skipFields: map[string]map[string]bool{
		"selector_expression": {"field": true},
		"keyed_element":       {"key": true},
	},
	skipKinds: map[string]bool{
		"field_identifier": true, "type_identifier": true, "package_identifier": true,
		"label_name": true,
	},
	nestedFuncs:       map[string]bool{"func_literal": true},
	patternContainers: map[string]bool{"expression_list": true},
	paramSkipFields:   map[string]bool{"type": true},
	paramSkipKinds:    map[string]bool{"type_identifier": true, "qualified_type": true},
	dispatch:          goDispatch,
}

// goDispatch Go语言语法节点调度，处理if/for/switch/break/return等控制流
func goDispatch(b *builder, n *sitter.Node) bool {
	switch n.Type() {
	case "block", "statement_list":
		b.buildSeq(n)
	case "if_statement":
		b.buildIf(n.ChildByFieldName("initializer"), n.ChildByFieldName("condition"),
			n.ChildByFieldName("consequence"), n.ChildByFieldName("alternative"))
	case "for_statement":
		body := n.ChildByFieldName("body")
		if fc := childOfType(n, "for_clause"); fc != nil {
			b.buildLoop(loopParts{
				init:   fc.ChildByFieldName("initializer"),
				cond:   fc.ChildByFieldName("condition"),
				update: fc.ChildByFieldName("update"),
				body:   body,
			})
			return true
		}
		if rc := childOfType(n, "range_clause"); rc != nil {
			b.buildLoop(loopParts{headerStmt: rc, body: body})
			return true
		}
		// `for cond { … }` — the condition is the lone named child
		// that isn't the body; bare `for { … }` has none.
		var cond *sitter.Node
		for i := 0; i < int(n.NamedChildCount()); i++ {
			c := n.NamedChild(i)
			if c != nil && !c.Equal(body) && c.Type() != "comment" {
				cond = c
				break
			}
		}
		b.buildLoop(loopParts{cond: cond, body: body, infinite: cond == nil})
	case "expression_switch_statement", "type_switch_statement", "select_statement":
		b.buildGoSwitch(n)
	case "labeled_statement":
		if lbl := childOfType(n, "label_name"); lbl != nil {
			b.pendingLabel = lbl.Content(b.src)
		}
		for i := 0; i < int(n.NamedChildCount()); i++ {
			c := n.NamedChild(i)
			if c != nil && c.Type() != "label_name" {
				b.buildStmt(c)
			}
		}
		b.pendingLabel = ""
	case "break_statement":
		b.buildBreak(n, goJumpLabel(n, b.src))
	case "continue_statement":
		b.buildContinue(n, goJumpLabel(n, b.src))
	case "return_statement":
		b.buildReturn(n, "return", LabelReturn)
	case "fallthrough_statement":
		b.leaf(n, "fallthrough")
		b.pendingFallthrough = true
	case "defer_statement":
		// Defers run at function exit; they do not alter intra-block
		// flow, so the statement is recorded in place and flagged.
		b.leaf(n, "defer")
	case "go_statement":
		b.leaf(n, "go")
	default:
		return false
	}
	return true
}

// goJumpLabel 提取break/continue后可选的标记名
func goJumpLabel(n *sitter.Node, src []byte) string {
	if lbl := childOfType(n, "label_name"); lbl != nil {
		return lbl.Content(src)
	}
	return ""
}

// buildGoSwitch 处理Go表达式switch、类型switch、select；case默认不穿透，仅fallthrough显式串联分支
func (b *builder) buildGoSwitch(n *sitter.Node) {
	b.ensureCur()
	if init := n.ChildByFieldName("initializer"); init != nil {
		b.buildStmt(init)
	}
	if alias := n.ChildByFieldName("alias"); alias != nil {
		// Type switch `switch v := x.(type)`: the alias binds v as a
		// definition, the switched value field is a read. (The grammar
		// always exposes `value` for the subject, so the binding lives
		// in the alias field, not value.)
		st := b.recordNode(alias, "cond")
		st.Defs, _ = extractDefUse(b.spec, b.src, alias, true)
		if v := n.ChildByFieldName("value"); v != nil {
			_, st.Uses = extractDefUse(b.spec, b.src, v, false)
		}
	} else if v := n.ChildByFieldName("value"); v != nil {
		b.addStmt(v, "cond")
	}
	head := b.cur
	after := b.newBlock("switch_end")
	// Go `break` (labeled or bare) exits the switch/select, not the
	// enclosing loop. Push a break-only frame (no continue target, so
	// `continue` still skips past it to the loop) and consume any
	// pending label from an enclosing labeled statement.
	b.pushFrame(frame{label: b.takeLabel(), breakTo: after})
	defer b.popFrame()
	hasDefault := false
	var pendingFT *Block
	for i := 0; i < int(n.NamedChildCount()); i++ {
		c := n.NamedChild(i)
		if c == nil {
			continue
		}
		switch c.Type() {
		case "expression_case", "type_case", "communication_case", "default_case":
		default:
			continue
		}
		caseBlock := b.newBlock("case")
		b.edge(head, caseBlock, LabelCase)
		if pendingFT != nil {
			b.edge(pendingFT, caseBlock, LabelSeq)
			pendingFT = nil
		}
		b.cur = caseBlock
		if c.Type() == "default_case" {
			hasDefault = true
		} else if c.Type() == "communication_case" {
			if comm := c.ChildByFieldName("communication"); comm != nil {
				b.addStmt(comm, "case")
			}
		} else if v := c.ChildByFieldName("value"); v != nil {
			b.addStmt(v, "case")
		} else if tn := c.ChildByFieldName("type"); tn != nil {
			b.addStmt(tn, "case")
		}
		if sl := childOfType(c, "statement_list"); sl != nil {
			b.buildSeq(sl)
		}
		if b.pendingFallthrough {
			pendingFT = b.cur
			b.pendingFallthrough = false
			b.cur = nil
		}
		if b.cur != nil {
			b.edge(b.cur, after, LabelSeq)
		}
	}
	if !hasDefault {
		b.edge(head, after, LabelFalse)
	}
	b.cur = after
}
