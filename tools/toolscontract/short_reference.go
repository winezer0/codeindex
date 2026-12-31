package toolscontract

import (
	"context"
	"time"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/shortref"
	"github.com/winezer0/parser/basetypes"
)

// ReferenceScope identifies the issuing namespace and exact query snapshot.
// Namespace identifies the index for ordinal nodes and the result registry for
// paths and temporary endpoints. Native node references use their snapshot as
// the namespace. Snapshot uses the complete query snapshot identity.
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

// ShortReference is an identity issued in one query scope.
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
	// NativeKind explicitly classifies unprefixed graph identities.
	NativeKind shortref.Kind
	// GraphGeneration is present only when the identity belongs to a persistent archive.
	GraphGeneration string
}

// ReferenceKind validates a binding using the recorded native type or the historical ordinal codec.
func (b ReferenceBinding) ReferenceKind() (shortref.Kind, error) {
	if b.Err != nil {
		return 0, b.Err
	}
	ref := b.Reference
	if b.CanonicalID == "" || ref.Value == "" || ref.Scope.Namespace == "" || ref.Scope.Snapshot == "" {
		return 0, shortref.ErrInvalid
	}
	if b.NativeKind != 0 {
		switch b.NativeKind {
		case shortref.Node, shortref.Path, shortref.Endpoint:
		default:
			return 0, shortref.ErrInvalid
		}
		if ref.Value != b.CanonicalID {
			return 0, shortref.ErrInvalid
		}
		_, err := basetypes.ParseNativeID(ref.Value)
		return b.NativeKind, err
	}
	kind := shortref.Kind(ref.Value[0])
	_, err := shortref.Decode(ref.Value, kind)
	return kind, err
}

// ResultReferenceRequest contains the graph objects selected for publication.
type ResultReferenceRequest struct {
	Snapshot    string
	Paths       []GraphPath
	EndpointIDs []string
	// ArchivePaths selects persisted native paths for cold replay. This mode accepts complete paths only.
	ArchivePaths bool
	// ArchiveOwner atomically retains archived paths for one resumable execution.
	ArchiveOwner string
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

// ArchivedPathHoldReleaser releases all dependencies for a completed archive owner.
type ArchivedPathHoldReleaser interface {
	ReleaseArchivedPathHolds(ctx context.Context, owner string) error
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
