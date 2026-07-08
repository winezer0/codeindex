package cfg

import (
	sitter "github.com/winezer0/codeindex/parser/tsitter"
	jslang "github.com/winezer0/codeindex/parser/tsitter/javascript"
	tsxlang "github.com/winezer0/codeindex/parser/tsitter/tsx"
	tslang "github.com/winezer0/codeindex/parser/tsitter/typescript"
)

// ---------------------------------------------------------------------------
// JavaScript / TypeScript
// ---------------------------------------------------------------------------

// jsLikeSpec 生成JS/TS/TSX共用语言规范，仅区分语法库与标识名
func jsLikeSpec(name string, grammar func() *sitter.Language) *langSpec {
	return &langSpec{
		name:      name,
		grammar:   grammar,
		classWrap: true,
		funcKinds: map[string]bool{
			"function_declaration": true, "function_expression": true, "function": true,
			"generator_function_declaration": true, "generator_function": true,
			"method_definition": true, "arrow_function": true,
		},
		identKinds: map[string]bool{
			"identifier": true, "shorthand_property_identifier_pattern": true,
		},
		assigns: map[string]assignRule{
			"variable_declarator":             {lhsField: "name", mode: augNever},
			"assignment_expression":           {lhsField: "left", mode: augNever},
			"augmented_assignment_expression": {lhsField: "left", mode: augAlways},
			"assignment_pattern":              {lhsField: "left", mode: augNever},
		},
		updates: map[string]updateRule{
			"update_expression": {field: "argument"},
		},
		skipFields: map[string]map[string]bool{
			"member_expression": {"property": true},
			"pair":              {"key": true},
			"pair_pattern":      {"key": true},
		},
		skipKinds: map[string]bool{
			"property_identifier": true, "statement_identifier": true,
			"type_annotation": true, "type_identifier": true, "predefined_type": true,
		},
		nestedFuncs: map[string]bool{
			"function_declaration": true, "function_expression": true, "function": true,
			"generator_function_declaration": true, "generator_function": true,
			"method_definition": true, "arrow_function": true, "class_declaration": true,
			"class": true,
		},
		patternContainers: map[string]bool{
			"array_pattern": true, "object_pattern": true, "pair_pattern": true,
			"rest_pattern": true,
		},
		paramSkipFields: map[string]bool{"type": true, "value": true, "right": true},
		paramSkipKinds:  map[string]bool{"type_annotation": true},
		dispatch:        jsDispatch,
	}
}

var (
	jsSpec  = jsLikeSpec("javascript", jslang.GetLanguage)
	tsSpec  = jsLikeSpec("typescript", tslang.GetLanguage)
	tsxSpec = jsLikeSpec("tsx", tsxlang.GetLanguage)
)

func jsDispatch(b *builder, n *sitter.Node) bool {
	switch n.Type() {
	case "statement_block":
		b.buildSeq(n)
	case "if_statement":
		b.buildIf(nil, n.ChildByFieldName("condition"),
			n.ChildByFieldName("consequence"), n.ChildByFieldName("alternative"))
	case "else_clause":
		for i := 0; i < int(n.NamedChildCount()); i++ {
			if c := n.NamedChild(i); c != nil {
				b.buildStmt(c)
			}
		}
	case "while_statement":
		b.buildLoop(loopParts{cond: n.ChildByFieldName("condition"), body: n.ChildByFieldName("body")})
	case "do_statement":
		b.buildLoop(loopParts{cond: n.ChildByFieldName("condition"), body: n.ChildByFieldName("body"), postTest: true})
	case "for_statement":
		b.buildLoop(loopParts{
			init:   n.ChildByFieldName("initializer"),
			cond:   n.ChildByFieldName("condition"),
			update: n.ChildByFieldName("increment"),
			body:   n.ChildByFieldName("body"),
		})
	case "for_in_statement":
		b.buildLoop(loopParts{headerStmt: n, headerStmtOnlyHeaderFields: true, body: n.ChildByFieldName("body")})
	case "switch_statement":
		b.buildJsSwitch(n)
	case "try_statement":
		p := tryParts{bodyNode: n.ChildByFieldName("body")}
		if h := n.ChildByFieldName("handler"); h != nil {
			p.handlers = append(p.handlers, handlerPart{
				headerNode: h.ChildByFieldName("parameter"),
				headerDefs: true,
				bodyNode:   h.ChildByFieldName("body"),
			})
		}
		if f := n.ChildByFieldName("finalizer"); f != nil {
			p.finallyNode = f.ChildByFieldName("body")
		}
		b.buildTry(p)
	case "labeled_statement":
		if lbl := n.ChildByFieldName("label"); lbl != nil {
			b.pendingLabel = lbl.Content(b.src)
		}
		if body := n.ChildByFieldName("body"); body != nil {
			b.buildStmt(body)
		}
		b.pendingLabel = ""
	case "break_statement":
		b.buildBreak(n, fieldText(n, "label", b.src))
	case "continue_statement":
		b.buildContinue(n, fieldText(n, "label", b.src))
	case "return_statement":
		b.buildReturn(n, "return", LabelReturn)
	case "throw_statement":
		b.buildReturn(n, "throw", LabelException)
	default:
		return false
	}
	return true
}

// buildJsSwitch models C-style fallthrough: consecutive cases chain
// unless a break/return terminated the previous one; break targets
// the switch end. Java arrow rules (`case 1 -> …`) never fall
// through, so they bypass the fallthrough chaining and edge straight
// to the switch end.
func (b *builder) buildJsSwitch(n *sitter.Node) {
	b.ensureCur()
	if v := n.ChildByFieldName("value"); v != nil {
		b.addStmt(v, "cond")
	} else if v := n.ChildByFieldName("condition"); v != nil {
		b.addStmt(v, "cond")
	}
	head := b.cur
	after := b.newBlock("switch_end")
	b.pushFrame(frame{breakTo: after})
	hasDefault := false
	var prevEnd *Block
	body := n.ChildByFieldName("body")
	if body == nil {
		body = n
	}
	for i := 0; i < int(body.NamedChildCount()); i++ {
		c := body.NamedChild(i)
		if c == nil {
			continue
		}
		var isDefault, isArrowRule bool
		switch c.Type() {
		case "switch_case":
		case "switch_default":
			isDefault = true
		case "switch_block_statement_group":
			isDefault = javaGroupIsDefault(c)
		case "switch_rule":
			// Arrow form: `case 1 -> { … }`. No fallthrough.
			isDefault = javaGroupIsDefault(c)
			isArrowRule = true
		default:
			continue
		}
		caseBlock := b.newBlock("case")
		b.edge(head, caseBlock, LabelCase)
		if prevEnd != nil && !isArrowRule {
			b.edge(prevEnd, caseBlock, LabelSeq)
		}
		b.cur = caseBlock
		if isDefault {
			hasDefault = true
		}
		b.buildCaseGroupBody(c)
		if isArrowRule {
			// Implicit break: the rule's end leaves the switch directly
			// and does not chain into the next rule.
			if b.cur != nil {
				b.edge(b.cur, after, LabelSeq)
			}
			prevEnd = nil
			continue
		}
		prevEnd = b.cur
	}
	b.popFrame()
	if prevEnd != nil {
		b.edge(prevEnd, after, LabelSeq)
	}
	if !hasDefault {
		b.edge(head, after, LabelFalse)
	}
	b.cur = after
}

// buildCaseGroupBody 先输出case匹配条件表达式语句，再输出分支内业务语句
// 同时兼容两类语法结构：
// JS 的 switch_case / switch_default（通过value字段存放匹配值、多个body字段存放分支语句）
// Java 的 switch_block_statement_group（多个switch_label子节点存放匹配条件，后续紧跟分支语句）
func (b *builder) buildCaseGroupBody(c *sitter.Node) {
	if v := c.ChildByFieldName("value"); v != nil {
		b.addStmt(v, "case")
	}
	cnt := int(c.ChildCount())
	for i := 0; i < cnt; i++ {
		ch := c.Child(i)
		if ch == nil || !ch.IsNamed() {
			continue
		}
		f := c.FieldNameForChild(i)
		if f == "value" {
			continue
		}
		if ch.Type() == "switch_label" {
			if ch.NamedChildCount() > 0 {
				b.addStmt(ch, "case")
			}
			continue
		}
		if f == "body" || f == "" {
			b.buildStmt(ch)
		}
	}
}

func fieldText(n *sitter.Node, field string, src []byte) string {
	if c := n.ChildByFieldName(field); c != nil {
		return c.Content(src)
	}
	return ""
}
