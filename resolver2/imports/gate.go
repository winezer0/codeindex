package imports

import (
	"iter"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// HasLanguage reports whether the graph store contains any node of
// the given language. Leverages the store's HasLanguage method when
// available (cheap LIMIT-1 probe on disk backends); conservatively
// returns true on stores that don't implement it so language-gated
// passes still run rather than being silently skipped.
func HasLanguage(g graph_store.Store, lang string) bool {
	if hl, ok := g.(interface{ HasLanguage(string) bool }); ok {
		return hl.HasLanguage(lang)
	}
	return true
}

// NodesByKindLang yields nodes of the given kind AND language, pushed
// server-side when the store supports it (so only the matching language's
// nodes cross the boundary), else NodesByKind + an in-Go language
// filter.
func NodesByKindLang(g graph_store.Store, kind basetypes.NodeKind, lang string) iter.Seq[*basetypes.Node] {
	if nl, ok := g.(interface {
		NodesByKindLang(basetypes.NodeKind, string) iter.Seq[*basetypes.Node]
	}); ok {
		return nl.NodesByKindLang(kind, lang)
	}
	return func(yield func(*basetypes.Node) bool) {
		for n := range g.NodesByKind(kind) {
			if n != nil && n.Language == lang {
				if !yield(n) {
					return
				}
			}
		}
	}
}
