package languages

import (
	"bytes"
	"strings"

	"github.com/winezer0/codeindex/parser/basetypes"
	sitter "github.com/winezer0/codeindex/parser/tsitter"
)

// scanGoPragmas inspects up to 5 source lines immediately before a
// function or method declaration looking for `//go:*` or `//export`
// comments and stamps them onto the node's Meta. Lets callers flag
// special Go entry points (cgo exports, linkname) so dead-code
// detection doesn't mark them as dead.
//
// Allocation contract: scans backwards using bytes.LastIndexByte
// against the original src — no per-call lineStarts slice, no per-
// line string copy until a pragma actually matches. The predecessor
// implementation built an O(startLine) []int of line offsets per
// call, which on a Go monorepo like k8s (12 k+ .go files, hundreds
// of symbols each) was the single biggest allocation in the
// indexer (4.57 GB / 14 % of total).
func scanGoPragmas(src []byte, startLine int, node *basetypes.Node) {
	// startLine is 0-based (matches tree-sitter's row numbering at the
	// call site). One forward scan locates the '\n' that ends row
	// startLine − 1, and the backward walk from there is bounded at 5
	// iterations regardless of file size.
	if startLine <= 0 || len(src) == 0 {
		return
	}
	end := -1
	{
		row := 0
		for i := 0; i < len(src); i++ {
			if src[i] != '\n' {
				continue
			}
			row++
			end = i
			if row == startLine {
				break
			}
		}
	}
	if end < 0 {
		return
	}
	for scanned := 0; scanned < 5 && end >= 0; scanned++ {
		prev := bytes.LastIndexByte(src[:end], '\n')
		line := bytes.TrimSpace(src[prev+1 : end])
		if len(line) != 0 && !bytes.HasPrefix(line, []byte("//")) {
			return
		}
		if bytes.HasPrefix(line, []byte("//export ")) {
			node.Meta["cgo_export"] = true
			return
		}
		if bytes.HasPrefix(line, []byte("//go:linkname ")) {
			node.Meta["go_linkname"] = true
			return
		}
		if prev < 0 {
			return
		}
		end = prev
	}
}

// goTypeParams reads the `type_parameters` child of a Go declaration
// node (function_declaration, method_declaration, type_spec) and
// returns the declared type parameters as a list of {name, bound}
// maps. Multi-name parameter declarations like `[T, U comparable]`
// produce one entry per name, each with the same bound. Returns nil
// when the declaration is not generic.
func goTypeParams(decl *sitter.Node, src []byte) []map[string]string {
	if decl == nil {
		return nil
	}
	tps := decl.ChildByFieldName("type_parameters")
	if tps == nil {
		// type_spec uses a different field shape — fall back to a
		// child-type scan.
		for i := 0; i < int(decl.ChildCount()); i++ {
			c := decl.Child(i)
			if c != nil && c.Type() == "type_parameter_list" {
				tps = c
				break
			}
		}
	}
	if tps == nil {
		return nil
	}
	var out []map[string]string
	for i := 0; i < int(tps.NamedChildCount()); i++ {
		pd := tps.NamedChild(i)
		if pd == nil {
			continue
		}
		if pd.Type() != "parameter_declaration" && pd.Type() != "type_parameter_declaration" {
			continue
		}
		// One parameter_declaration may carry multiple identifier
		// names that share a single type/bound:
		// `[T, U comparable]` → two names, one bound.
		var names []string
		var bound string
		// Names appear via ChildByFieldName("name") — Go grammar uses
		// field 'name' for the leading identifier list. For multi-name
		// declarations the grammar emits multiple entries with the
		// same field name; we walk children to find them all.
		for j := 0; j < int(pd.ChildCount()); j++ {
			c := pd.Child(j)
			if c == nil {
				continue
			}
			t := c.Type()
			if t == "identifier" || t == "field_identifier" || t == "type_identifier" {
				names = append(names, c.Content(src))
			}
		}
		if tn := pd.ChildByFieldName("type"); tn != nil {
			bound = strings.TrimSpace(tn.Content(src))
		}
		for _, n := range names {
			entry := map[string]string{"name": n}
			if bound != "" {
				entry["bound"] = bound
			}
			out = append(out, entry)
		}
	}
	return out
}

// ownReceiverField returns the single field name when a selector-call receiver
// is exactly `<recvName>.<field>` — the one-hop case `s.counter.Increment()`
// where counter is a field of the enclosing method's own receiver. Deeper
// chains (s.a.b) and call expressions return ok=false so the indirect-mutation
// synthesizer never over-attributes past the first own-receiver hop.
func ownReceiverField(receiver, recvName string) (string, bool) {
	prefix := recvName + "."
	if !strings.HasPrefix(receiver, prefix) {
		return "", false
	}
	rest := receiver[len(prefix):]
	if rest == "" || strings.ContainsAny(rest, ".([ ") {
		return "", false
	}
	return rest, true
}
