package graph_store

import "sync"

// Store is the unified persistence interface.
//
// All reads go through ContextReader. Mutation methods remain synchronous
// until the write-side cancellation migration is completed.
type Store interface {
	ContextReader
	MutationWriter
	ResolveMutex() *sync.Mutex
}
