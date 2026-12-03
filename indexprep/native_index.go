package indexprep

import (
	"context"
	"fmt"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/indexer"
)

// indexStore closes parser and indexer resources before the caller seals the database.
func indexStore(ctx context.Context, root string, store *graph_sqlite.Store, config indexer.IndexConfig, update bool) (result *indexer.IndexResult, err error) {
	registry := indexer.NewRegistryWithOptions(config.ParserOptions)
	defer func() { err = joinCloseError(err, registry.Close(), closeRegistryError) }()
	idx, err := indexer.New(store, registry, config, nil)
	if err != nil {
		return nil, fmt.Errorf(createIndexerError, err)
	}
	defer func() { err = joinCloseError(err, idx.Close(), closeIndexerError) }()
	if update {
		result, err = idx.ReindexCurrentFilesContext(ctx, root)
		if err != nil {
			return result, fmt.Errorf(updateError, err)
		}
	} else {
		result, err = idx.IndexCtx(ctx, root)
		if err != nil {
			return result, fmt.Errorf(buildError, err)
		}
	}
	return result, nil
}
