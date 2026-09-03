package graph_sqlite

import "github.com/winezer0/codeindex/graph/graph_store"

var _ graph_store.MutationWriter = (*Store)(nil)
