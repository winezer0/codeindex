package graph_store

import "errors"

// PathArchiveScope binds a result projection key to its durable graph identity.
type PathArchiveScope struct {
	Graph      DurableSnapshot `json:"graph"`
	SnapshotID string          `json:"snapshot_id"`
}

// ArchivedPath holds an opaque, versioned path serialized by the query layer.
type ArchivedPath struct {
	ID   string
	Data []byte
}

// ArchivedPathLookup is the ordered outcome of resolving one archived path ID.
type ArchivedPathLookup struct {
	ArchivedPath
	Err error
}

var (
	// ErrArchiveInput reports an invalid archive identity, payload, or policy.
	ErrArchiveInput = errors.New("path archive: invalid input")
	// ErrArchiveRevision reports an archive operation addressed to another index revision.
	ErrArchiveRevision = errors.New("path archive: index revision mismatch")
	// ErrArchiveCollision reports a different path identity under an existing key.
	ErrArchiveCollision = errors.New("path archive: path identity collision")
	// ErrArchiveCapacity reports that the publication cannot fit under the configured limits.
	ErrArchiveCapacity = errors.New("path archive: capacity exceeded")
	// ErrArchivedPathMissing reports that a path is absent or has expired.
	ErrArchivedPathMissing = errors.New("path archive: path missing or expired")
)

// Valid reports whether a locator contains all required durable identity fields.
func (s PathArchiveScope) Valid() bool {
	return s.Graph.InstanceID != "" && s.Graph.Generation != "" && s.SnapshotID != ""
}
