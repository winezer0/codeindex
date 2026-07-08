package cfg

import (
	sitter "github.com/winezer0/codeindex/parser/tsitter"
	pylang "github.com/winezer0/codeindex/parser/tsitter/python"
)

// ---------------------------------------------------------------------------
// Python
// ---------------------------------------------------------------------------

var pySpec = &langSpec{
	name:    "python",
	grammar: pylang.GetLanguage,
	dedent:  true,
	funcKinds: map[string]bool{
		"function_definition": true,
	},
	identKinds: map[string]bool{"identifier": true},
	assigns: map[string]assignRule{
		"assignment":           {lhsField: "left", mode: augNever},
		"augmented_assignment": {lhsField: "left", mode: augAlways},
		"named_expression":     {lhsField: "name", mode: augNever},
		"as_pattern":           {lhsField: "alias", mode: augNever},
	},
	updates: map[string]updateRule{},
	skipFields: map[string]map[string]bool{
		"attribute":        {"attribute": true},
		"keyword_argument": {"name": true},
	},
	skipKinds: map[string]bool{},
	nestedFuncs: map[string]bool{
		"function_definition": true, "lambda": true, "class_definition": true,
	},
	patternContainers: map[string]bool{
		"pattern_list": true, "tuple_pattern": true, "list_pattern": true,
		"as_pattern_target": true,
	},
	paramSkipFields: map[string]bool{"type": true, "value": true},
	paramSkipKinds:  map[string]bool{"type": true},
	dispatch:        pyDispatch,
}

// pyDispatch Python语法调度：if/elif链式、while/for-else、try-except、match模式匹配
func pyDispatch(b *builder, n *sitter.Node) bool {
	switch n.Type() {
	case "block":
		b.buildSeq(n)
	case "if_statement":
		b.buildIfChain(n.ChildByFieldName("condition"), n.ChildByFieldName("consequence"),
			childrenByField(n, "alternative"))
	case "elif_clause":
		// Reached only via buildIfChain recursion fallback.
		b.buildIfChain(n.ChildByFieldName("condition"), n.ChildByFieldName("consequence"), nil)
	case "else_clause":
		if body := n.ChildByFieldName("body"); body != nil {
			b.buildStmt(body)
		} else {
			b.buildSeq(n)
		}
	case "while_statement":
		b.buildLoop(loopParts{
			cond:     n.ChildByFieldName("condition"),
			body:     n.ChildByFieldName("body"),
			elseNode: n.ChildByFieldName("alternative"),
		})
	case "for_statement":
		b.buildLoop(loopParts{
			headerStmt:                 n,
			headerStmtOnlyHeaderFields: true,
			body:                       n.ChildByFieldName("body"),
			elseNode:                   n.ChildByFieldName("alternative"),
		})
	case "try_statement":
		b.buildPyTry(n)
	case "with_statement":
		// `with` introduces bindings but no branching beyond the
		// (ignored) exception path already modeled by try blocks.
		if cl := childOfType(n, "with_clause"); cl != nil {
			b.leaf(cl, "with")
		}
		if body := n.ChildByFieldName("body"); body != nil {
			b.buildStmt(body)
		}
	case "break_statement":
		b.buildBreak(n, "")
	case "continue_statement":
		b.buildContinue(n, "")
	case "return_statement":
		b.buildReturn(n, "return", LabelReturn)
	case "raise_statement":
		b.buildReturn(n, "throw", LabelException)
	case "match_statement":
		b.buildPyMatch(n)
	default:
		return false
	}
	return true
}

// buildPyMatch 处理Python 3.10+ match模式匹配，每个case独立分支无穿透
func (b *builder) buildPyTry(n *sitter.Node) {
	p := tryParts{bodyNode: n.ChildByFieldName("body")}
	for i := 0; i < int(n.NamedChildCount()); i++ {
		c := n.NamedChild(i)
		if c == nil {
			continue
		}
		switch c.Type() {
		case "except_clause", "except_group_clause":
			h := handlerPart{bodyNode: childOfType(c, "block")}
			if v := c.ChildByFieldName("value"); v != nil {
				h.headerNode = v
			}
			p.handlers = append(p.handlers, h)
		case "else_clause":
			p.elseNode = childOfType(c, "block")
		case "finally_clause":
			p.finallyNode = childOfType(c, "block")
		}
	}
	b.buildTry(p)
}

// buildPyTry 将Python try/except/else/else/finally映射到通用异常构造器
func (b *builder) buildPyMatch(n *sitter.Node) {
	b.ensureCur()
	if subj := n.ChildByFieldName("subject"); subj != nil {
		b.addStmt(subj, "cond")
	}
	head := b.cur
	after := b.newBlock("match_end")
	// The case clauses live inside the match's body block (stored
	// under the `alternative` field), not as direct children of the
	// match_statement, so descend into the body before scanning.
	scope := n.ChildByFieldName("body")
	if scope == nil {
		scope = n
	}
	matchedAll := false
	for i := 0; i < int(scope.NamedChildCount()); i++ {
		c := scope.NamedChild(i)
		if c == nil || c.Type() != "case_clause" {
			continue
		}
		caseBlock := b.newBlock("case")
		b.edge(head, caseBlock, LabelCase)
		b.cur = caseBlock
		// The case pattern binds names (capture patterns) — record it
		// as a definition; the guard, when present, reads.
		if pat := childOfType(c, "case_pattern"); pat != nil {
			st := b.recordNode(pat, "case")
			st.Defs, _ = extractDefUse(b.spec, b.src, pat, true)
			if g := c.ChildByFieldName("guard"); g != nil {
				_, st.Uses = extractDefUse(b.spec, b.src, g, false)
			}
			if isPyWildcardCase(pat) {
				matchedAll = true
			}
		}
		if body := c.ChildByFieldName("consequence"); body != nil {
			b.buildStmt(body)
		}
		if b.cur != nil {
			b.edge(b.cur, after, LabelSeq)
		}
	}
	if !matchedAll {
		b.edge(head, after, LabelFalse)
	}
	b.cur = after
}

// isPyWildcardCase 判断case是否为通配符case _，匹配后后续分支不可达
func isPyWildcardCase(pat *sitter.Node) bool {
	return pat.NamedChildCount() == 0
}
