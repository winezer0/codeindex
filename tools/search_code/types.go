// Package searchcode implements graph-aware hybrid code search.
package searchcode

import (
	"errors"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

var ErrEmptyQuery = errors.New("search code: empty query")

type Request struct {
	Query      string
	Limit      int
	RepoPrefix string
	Language   string
	Kinds      []basetypes.NodeKind
	// DisableTextSearch preserves the legacy search_symbols ranking path.
	DisableTextSearch bool
}

type Hit struct {
	Node         *basetypes.Node
	Score        float64
	MatchStages  []string
	MatchedTerms []string
	InEdges      []*basetypes.Edge
	OutEdges     []*basetypes.Edge
}

type Searcher struct {
	store graph_store.ContextReadPort
}

func New(store graph_store.ContextReadPort) (*Searcher, error) {
	if store == nil {
		return nil, errors.New("search code: nil graph store")
	}
	return &Searcher{store: store}, nil
}
