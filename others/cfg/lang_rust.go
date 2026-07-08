package cfg

import (
	"strings"

	sitter "github.com/winezer0/codeindex/parser/tsitter"
	rustlang "github.com/winezer0/codeindex/parser/tsitter/rust"
)

// ---------------------------------------------------------------------------
// Rust
// ---------------------------------------------------------------------------

var rustSpec = &langSpec{
	name:    "rust",
	grammar: rustlang.GetLanguage,
	funcKinds: map[string]bool{
		"function_item": true, "closure_expression": true,
	},
	identKinds: map[string]bool{"identifier": true},
	assigns: map[string]assignRule{
		"let_declaration":          {lhsField: "pattern", mode: augNever},
		"assignment_expression":    {lhsField: "left", mode: augNever},
		"compound_assignment_expr": {lhsField: "left", mode: augAlways},
		"let_condition":            {lhsField: "pattern", mode: augNever},
	},
	updates: map[string]updateRule{},
	skipFields: map[string]map[string]bool{
		"field_expression":     {"field": true},
		"tuple_struct_pattern": {"type": true},
		"struct_pattern":       {"type": true},
		"field_initializer":    {"field": true},
		// A match arm's guard hangs off the pattern node as the
		// `condition` field; it reads variables, it doesn't bind them,
		// so the binding walk must skip it.
		"match_pattern": {"condition": true},
	},
	skipKinds: map[string]bool{
		"type_identifier": true, "primitive_type": true, "field_identifier": true,
		"scoped_identifier": true, "scoped_type_identifier": true, "lifetime": true,
		"type_arguments": true, "label": true,
	},
	nestedFuncs: map[string]bool{
		"closure_expression": true, "function_item": true,
	},
	patternContainers: map[string]bool{
		"tuple_pattern": true, "tuple_struct_pattern": true, "struct_pattern": true,
		"slice_pattern": true, "reference_pattern": true, "mut_pattern": true,
		"field_pattern": true, "or_pattern": true, "match_pattern": true,
	},
	paramSkipFields: map[string]bool{"type": true},
	paramSkipKinds:  map[string]bool{"type_identifier": true, "primitive_type": true, "reference_type": true},
	dispatch:        rustDispatch,
}

func rustDispatch(b *builder, n *sitter.Node) bool {
	switch n.Type() {
	case "block":
		b.buildSeq(n)
	case "expression_statement":
		// Unwrap so control-flow expressions in statement position
		// (if/while/match/loop) reach the cases below.
		if c := n.NamedChild(0); c != nil {
			b.buildStmt(c)
			return true
		}
		return false
	case "if_expression":
		b.buildIf(nil, n.ChildByFieldName("condition"),
			n.ChildByFieldName("consequence"), n.ChildByFieldName("alternative"))
	case "else_clause":
		for i := 0; i < int(n.NamedChildCount()); i++ {
			if c := n.NamedChild(i); c != nil {
				b.buildStmt(c)
			}
		}
	case "while_expression":
		b.pendingLabel = rustLoopOwnLabel(n, b.src)
		b.buildLoop(loopParts{cond: n.ChildByFieldName("condition"), body: n.ChildByFieldName("body")})
	case "loop_expression":
		b.pendingLabel = rustLoopOwnLabel(n, b.src)
		b.buildLoop(loopParts{body: n.ChildByFieldName("body"), infinite: true})
	case "for_expression":
		b.pendingLabel = rustLoopOwnLabel(n, b.src)
		b.buildLoop(loopParts{headerStmt: n, headerStmtOnlyHeaderFields: true, body: n.ChildByFieldName("body")})
	case "match_expression":
		b.buildRustMatch(n)
	case "break_expression":
		b.buildBreak(n, rustLoopLabel(n, b.src))
	case "continue_expression":
		b.buildContinue(n, rustLoopLabel(n, b.src))
	case "return_expression":
		b.buildReturn(n, "return", LabelReturn)
	default:
		return false
	}
	return true
}

// rustLoopLabel extracts the label off a break/continue expression
// (`break 'outer`). The vendored grammar exposes the label as a child
// of node type `label` whose first identifier is the lifetime name.
func rustLoopLabel(n *sitter.Node, src []byte) string {
	return rustLabelName(childOfType(n, "label"), src)
}

// rustLoopOwnLabel extracts the label a loop declares for itself
// (`'outer: loop { … }`). The label is a `label` child of the loop
// expression, ahead of the body.
func rustLoopOwnLabel(n *sitter.Node, src []byte) string {
	return rustLabelName(childOfType(n, "label"), src)
}

// rustLabelName normalises a `label` node to its bare name (no
// leading `'`). The label identifier is the node's first child; fall
// back to the node text for grammar shapes that inline it.
func rustLabelName(lbl *sitter.Node, src []byte) string {
	if lbl == nil {
		return ""
	}
	text := lbl.Content(src)
	if id := childOfType(lbl, "identifier"); id != nil {
		text = id.Content(src)
	}
	return strings.TrimPrefix(strings.TrimSpace(text), "'")
}

// buildRustMatch dispatches each arm off the subject; arms never
// fall through and the match is exhaustive, so there is no
// unmatched-subject edge.
func (b *builder) buildRustMatch(n *sitter.Node) {
	b.ensureCur()
	if v := n.ChildByFieldName("value"); v != nil {
		b.addStmt(v, "cond")
	}
	head := b.cur
	after := b.newBlock("match_end")
	body := n.ChildByFieldName("body")
	if body == nil {
		b.cur = after
		return
	}
	for i := 0; i < int(body.NamedChildCount()); i++ {
		arm := body.NamedChild(i)
		if arm == nil || arm.Type() != "match_arm" {
			continue
		}
		caseBlock := b.newBlock("case")
		b.edge(head, caseBlock, LabelCase)
		b.cur = caseBlock
		if pat := arm.ChildByFieldName("pattern"); pat != nil {
			// Arm patterns bind names; the guard (if any) reads. The
			// guard lives on the pattern node as its `condition` field
			// (skipped by the binding walk via skipFields), so the
			// asDef pass over the pattern yields only the captures.
			st := b.recordNode(pat, "case")
			defs, _ := extractDefUse(b.spec, b.src, pat, true)
			st.Defs = defs
			if g := pat.ChildByFieldName("condition"); g != nil {
				_, uses := extractDefUse(b.spec, b.src, g, false)
				st.Uses = uses
			}
		}
		if v := arm.ChildByFieldName("value"); v != nil {
			b.buildStmt(v)
		}
		if b.cur != nil {
			b.edge(b.cur, after, LabelSeq)
		}
	}
	b.cur = after
}
