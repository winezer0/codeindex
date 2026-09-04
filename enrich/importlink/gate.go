package importlink

import (
	"context"
	"iter"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// HasLanguage reports whether the graph store contains nodes of the specified language.
func HasLanguage(ctx context.Context, g graph_store.ContextReader, lang string) (bool, error) {
	if hl, ok := g.(interface{ HasLanguage(string) bool }); ok {
		return hl.HasLanguage(lang), nil
	}
	// Conservative default: check by scanning nodes.
	nodes, err := graph_store.ReadNodesByKindStrict(ctx, g, basetypes.KindFile)
	if err != nil {
		return false, err
	}
	for n := range nodes {
		if n != nil && n.Language == lang {
			return true, nil
		}
	}
	return false, nil
}

// NodesByKindLang yields nodes of the given kind AND language.
func NodesByKindLang(ctx context.Context, g graph_store.ContextReader, kind basetypes.NodeKind, lang string) (iter.Seq[*basetypes.Node], error) {
	if nl, ok := g.(interface {
		NodesByKindLang(basetypes.NodeKind, string) iter.Seq[*basetypes.Node]
	}); ok {
		return nl.NodesByKindLang(kind, lang), nil
	}
	nodes, err := graph_store.ReadNodesByKindStrict(ctx, g, kind)
	if err != nil {
		return nil, err
	}
	return func(yield func(*basetypes.Node) bool) {
		for n := range nodes {
			if n != nil && n.Language == lang {
				if !yield(n) {
					return
				}
			}
		}
	}, nil
}
