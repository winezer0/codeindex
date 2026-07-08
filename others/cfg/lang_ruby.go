package cfg

import (
	sitter "github.com/winezer0/codeindex/parser/tsitter"
	rubylang "github.com/winezer0/codeindex/parser/tsitter/ruby"
)

// ---------------------------------------------------------------------------
// Ruby
// ---------------------------------------------------------------------------

var rubySpec = &langSpec{
	name:    "ruby",
	grammar: rubylang.GetLanguage,
	funcKinds: map[string]bool{
		"method": true, "singleton_method": true,
	},
	identKinds: map[string]bool{"identifier": true},
	assigns: map[string]assignRule{
		"assignment":          {lhsField: "left", mode: augNever},
		"operator_assignment": {lhsField: "left", mode: augAlways},
	},
	updates: map[string]updateRule{},
	skipFields: map[string]map[string]bool{
		"call": {"method": true},
	},
	skipKinds: map[string]bool{
		"constant": true, "instance_variable": true, "class_variable": true,
		"global_variable": true, "symbol": true, "hash_key_symbol": true,
	},
	nestedFuncs: map[string]bool{
		"method": true, "singleton_method": true, "lambda": true,
		"do_block": true, "block": true, "class": true, "module": true,
	},
	patternContainers: map[string]bool{
		"left_assignment_list": true, "destructured_left_assignment": true,
		"rest_assignment": true,
	},
	paramSkipFields: map[string]bool{"value": true},
	paramSkipKinds:  map[string]bool{},
	dispatch:        rubyDispatch,
}

func rubyDispatch(b *builder, n *sitter.Node) bool {
	switch n.Type() {
	case "body_statement", "begin":
		b.buildRubyBody(n)
	case "then", "do", "else", "ensure":
		b.buildSeq(n)
	case "if", "unless":
		b.buildIf(nil, n.ChildByFieldName("condition"),
			n.ChildByFieldName("consequence"), n.ChildByFieldName("alternative"))
	case "elsif":
		b.buildIf(nil, n.ChildByFieldName("condition"),
			n.ChildByFieldName("consequence"), n.ChildByFieldName("alternative"))
	case "if_modifier", "unless_modifier":
		b.buildIf(nil, n.ChildByFieldName("condition"), n.ChildByFieldName("body"), nil)
	case "while", "until":
		b.buildLoop(loopParts{cond: n.ChildByFieldName("condition"), body: n.ChildByFieldName("body")})
	case "while_modifier", "until_modifier":
		b.buildLoop(loopParts{cond: n.ChildByFieldName("condition"), body: n.ChildByFieldName("body")})
	case "for":
		b.buildLoop(loopParts{headerStmt: n, headerStmtOnlyHeaderFields: true, body: n.ChildByFieldName("body")})
	case "case":
		b.buildRubyCase(n)
	case "call":
		blk := n.ChildByFieldName("block")
		if blk == nil {
			blk = childOfType(n, "do_block")
		}
		if blk == nil {
			blk = childOfType(n, "block")
		}
		if blk == nil {
			return false // plain call — leaf statement
		}
		b.buildRubyBlockCall(n, blk)
	case "break":
		b.buildBreak(n, "")
	case "next", "redo":
		b.buildContinue(n, "")
	case "return":
		b.buildReturn(n, "return", LabelReturn)
	case "raise", "throw":
		b.buildReturn(n, "throw", LabelException)
	default:
		return false
	}
	return true
}

// buildRubyBody handles statement sequences that may carry method-
// level or begin-level rescue/ensure/else clauses.
func (b *builder) buildRubyBody(n *sitter.Node) {
	var mainStmts []*sitter.Node
	var p tryParts
	hasClauses := false
	for i := 0; i < int(n.NamedChildCount()); i++ {
		c := n.NamedChild(i)
		if c == nil {
			continue
		}
		switch c.Type() {
		case "rescue":
			hasClauses = true
			h := handlerPart{}
			if v := c.ChildByFieldName("variable"); v != nil {
				h.headerNode = v
				h.headerDefs = true
			} else if ex := c.ChildByFieldName("exceptions"); ex != nil {
				h.headerNode = ex
			}
			h.bodyNode = c.ChildByFieldName("body")
			p.handlers = append(p.handlers, h)
		case "ensure":
			hasClauses = true
			p.finallyNode = c
		case "else":
			hasClauses = true
			p.elseNode = c
		default:
			mainStmts = append(mainStmts, c)
		}
	}
	if !hasClauses {
		for _, st := range mainStmts {
			b.buildStmt(st)
		}
		return
	}
	p.bodyStmts = mainStmts
	b.buildTry(p)
}

// buildRubyCase dispatches each `when` off the subject; clauses
// never fall through.
func (b *builder) buildRubyCase(n *sitter.Node) {
	b.ensureCur()
	if v := n.ChildByFieldName("value"); v != nil {
		b.addStmt(v, "cond")
	}
	head := b.cur
	after := b.newBlock("case_end")
	hasElse := false
	for i := 0; i < int(n.NamedChildCount()); i++ {
		c := n.NamedChild(i)
		if c == nil {
			continue
		}
		switch c.Type() {
		case "when", "in_clause":
			caseBlock := b.newBlock("case")
			b.edge(head, caseBlock, LabelCase)
			b.cur = caseBlock
			if pat := c.ChildByFieldName("pattern"); pat != nil {
				b.addStmt(pat, "case")
			}
			if body := c.ChildByFieldName("body"); body != nil {
				b.buildStmt(body)
			}
			if b.cur != nil {
				b.edge(b.cur, after, LabelSeq)
			}
		case "else":
			hasElse = true
			elseBlock := b.newBlock("case")
			b.edge(head, elseBlock, LabelCase)
			b.cur = elseBlock
			b.buildSeq(c)
			if b.cur != nil {
				b.edge(b.cur, after, LabelSeq)
			}
		}
	}
	if !hasElse {
		b.edge(head, after, LabelFalse)
	}
	b.cur = after
}

// buildRubyBlockCall models `receiver.each do |x| … end` as a loop:
// the call is the header (reads receiver + args), the block body may
// run zero or more times, and `next`/`break` behave like loop
// continue/break.
func (b *builder) buildRubyBlockCall(call, blk *sitter.Node) {
	b.ensureCur()
	header := b.newBlock("block_call")
	b.moveTo(header)
	// Uses come from the call minus the block body (the spec's
	// nestedFuncs already exclude do_block/block subtrees).
	b.addStmt(call, "loop")
	after := b.newBlock("block_end")
	bodyBlock := b.newBlock("block_body")
	b.edge(header, bodyBlock, LabelTrue)
	b.edge(header, after, LabelFalse)
	b.pushFrame(frame{label: b.takeLabel(), continueTo: header, breakTo: after, isLoop: true})
	b.cur = bodyBlock
	if params := blk.ChildByFieldName("parameters"); params != nil {
		st := b.recordNode(params, "param")
		defs, _ := extractDefUse(b.spec, b.src, params, true)
		st.Defs = defs
	}
	if body := blk.ChildByFieldName("body"); body != nil {
		// The block body is a body_statement; build it directly so
		// rescue clauses inside the block still work.
		b.buildStmt(body)
	}
	if b.cur != nil {
		b.edge(b.cur, header, LabelLoopBack)
	}
	b.popFrame()
	b.cur = after
}
