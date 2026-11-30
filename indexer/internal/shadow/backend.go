package shadow

import (
	"fmt"

	"github.com/winezer0/codeindex/graph/graph_store"
)

const atomicPublicationUnavailable = "indexer: backend requires scoped rollbackable batches, bindings, sidecars and metadata"

// atomicBackend is the complete transaction capability consumed by persistent publication.
type atomicBackend interface {
	graph_store.ShadowBatchWriter
	graph_store.ScopedShadowMetadataWriter
	graph_store.ScopedShadowSidecarWriter
}

// publicationBackend validates the transaction owner once and returns its typed capabilities.
func publicationBackend(store graph_store.ContextGraphWriter) (atomicBackend, error) {
	backend, ok := store.(atomicBackend)
	if !ok {
		return nil, fmt.Errorf(atomicPublicationUnavailable)
	}
	return backend, nil
}
