package graph_store

import "context"

// DurableSnapshot identifies one committed revision of a persistent graph instance.
// It is independent of the in-process identity used for query caches.
type DurableSnapshot struct {
	InstanceID string `json:"instance_id"`
	Generation string `json:"generation"`
}

// DurableSnapshotReader reads the identity from the same snapshot as graph facts.
type DurableSnapshotReader interface {
	DurableSnapshotContext(context.Context) (DurableSnapshot, error)
}
