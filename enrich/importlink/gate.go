package importlink

import (
	"context"
	"iter"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// HasLanguage reports whether the graph store contains nodes of the specified language.
func HasLanguage(g graph_store.Store, lang string) bool {
	if hl, ok := g.(interface{ HasLanguage(string) bool }); ok {
		return hl.HasLanguage(lang)
	}
	// Conservative default: check by scanning nodes.
	for n := range graph_store.ReadNodesByKindOrZero(context.Background(), g, basetypes.KindFile) {
		if n != nil && n.Language == lang {
			return true
		}
	}
	return false
}

// NodesByKindLang yields nodes of the given kind AND language.
func NodesByKindLang(g graph_store.Store, kind basetypes.NodeKind, lang string) iter.Seq[*basetypes.Node] {
	if nl, ok := g.(interface {
		NodesByKindLang(basetypes.NodeKind, string) iter.Seq[*basetypes.Node]
	}); ok {
		return nl.NodesByKindLang(kind, lang)
	}
	return func(yield func(*basetypes.Node) bool) {
		for n := range graph_store.ReadNodesByKindOrZero(context.Background(), g, kind) {
			if n != nil && n.Language == lang {
				if !yield(n) {
					return
				}
			}
		}
	}
}
