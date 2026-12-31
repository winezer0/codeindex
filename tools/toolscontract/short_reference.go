package toolscontract

import (
	"context"
	"time"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/shortref"
)

// ReferenceScope identifies the issuing namespace and exact query snapshot.
// Namespace identifies the index for nodes and the result registry for paths
// and temporary endpoints. Snapshot uses the complete query snapshot identity.
type ReferenceScope struct {
	Namespace string `json:"namespace"`
	Snapshot  string `json:"snapshot"`
}

// Validate checks that a reference scope belongs to the current snapshot.
func (s ReferenceScope) Validate(current ReferenceScope) error {
	if s.Namespace == "" || s.Snapshot == "" || s != current {
		return ErrRevisionMismatch
	}
	return nil
}

// ShortReference is a typed ordinal issued in one query scope.
type ShortReference struct {
	Scope ReferenceScope `json:"scope"`
	Value string         `json:"value"`
}

// Ordinal validates the scope and kind before decoding the reference.
func (r ShortReference) Ordinal(current ReferenceScope, kind shortref.Kind) (int64, error) {
	if err := r.Scope.Validate(current); err != nil {
		return 0, err
	}
	return shortref.Decode(r.Value, kind)
}

// ReferenceLookup specifies the expected kind independently of the wire prefix.
type ReferenceLookup struct {
	Reference ShortReference
	Kind      shortref.Kind
}

// ReferenceBinding returns the short reference and its canonical graph identity.
type ReferenceBinding struct {
	Reference   ShortReference
	CanonicalID string
	Err         error
}

// ResultReferenceRequest contains the graph objects selected for publication.
type ResultReferenceRequest struct {
	Snapshot    string
	Paths       []GraphPath
	EndpointIDs []string
	// ArchivePaths selects persisted native paths for cold replay. This mode accepts complete paths only.
	ArchivePaths bool
}

// ResultReferences preserves input order. A durable publication returns ArchiveScope and ArchivedPaths only.
type ResultReferences struct {
	Paths         []ReferenceBinding
	Endpoints     []ReferenceBinding
	ArchiveScope  *graph_store.PathArchiveScope
	ArchivedPaths []string
}

// ArchivedPathResult is the ordered result of loading a native path from its archived snapshot.
type ArchivedPathResult struct {
	ID   string
	Path GraphPath
	Err  error
}

// ArchivedPathReader loads a batch from its reserved archive scope without a live graph lease.
type ArchivedPathReader interface {
	ReadArchivedPaths(context.Context, graph_store.PathArchiveScope, []string) ([]ArchivedPathResult, error)
}

// ResultReferencePublisher publishes selected objects under the requested result lifetime.
type ResultReferencePublisher interface {
	PublishResultRefs(context.Context, ResultReferenceRequest) (ResultReferences, error)
}

// ResultReferenceStore owns publication and resolution outside the main graph.
type ResultReferenceStore interface {
	ResultReferencePublisher
	Namespace() string
	ResolveRefs(context.Context, ReferenceScope, []ReferenceLookup) ([]ReferenceBinding, error)
}

// ResultReferenceLease retains issued result references until release or the
// registry's retention deadline.
type ResultReferenceLease interface {
	ExpiresAt() time.Time
	Release(context.Context) error
}

// ResultReferenceLeaser reserves an already issued batch outside the graph database.
type ResultReferenceLeaser interface {
	LeaseResultRefs(context.Context, ReferenceScope, []ReferenceLookup) (ResultReferenceLease, error)
}

// ReferenceReader resolves published graph references without changing the graph.
// Results preserve the input order and duplicates. Individual failures are
// returned in ReferenceBinding.Err and backend failures abort the whole batch.
type ReferenceReader interface {
	LookupNodeRefs(context.Context, ReferenceScope, []string) ([]ReferenceBinding, error)
	ResolveRefs(context.Context, ReferenceScope, []ReferenceLookup) ([]ReferenceBinding, error)
}
