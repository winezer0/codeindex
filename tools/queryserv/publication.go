package queryserv

import (
	"errors"
	"fmt"
	"io"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
)

// PublicationMode distinguishes replacement storage from query-only facts.
type PublicationMode string

const (
	PublicationRebuiltRevision PublicationMode = "rebuilt_revision"
	PublicationQueryOverlay    PublicationMode = "query_overlay"
	publicationInvalidMode                     = "codeindex publication mode is invalid: %q"
	publicationInvalidPayload                  = "codeindex publication payload does not match its mode"
	publicationCurrentBackend                  = "codeindex publication cannot reuse its active backend"
	publicationFailure                         = "codeindex publication failed"
)

var errPublicationPayload = errors.New(publicationInvalidPayload)

// PublicationBackend supplies atomic read leases and one explicitly owned close operation.
type PublicationBackend interface {
	graph_store.ContextReadSessionProvider
	io.Closer
}

// Publication transfers ownership of Backend to Publish, including on rejection.
// ExpectedSnapshotIdentity binds production to its complete input snapshot.
// Overlay facts must name their base analysis revision; replacement storage carries no overlay.
type Publication struct {
	Mode                     PublicationMode
	ExpectedSnapshotIdentity string
	Backend                  PublicationBackend
	Facts                    *graphquery.EnrichedFactSet
}

// PublicationResult reports commit independently of resource-reclamation success.
type PublicationResult struct {
	Committed        bool   `json:"committed"`
	SnapshotIdentity string `json:"snapshot_identity,omitempty"`
	AnalysisRevision string `json:"analysis_revision,omitempty"`
}

// PublicationError preserves a committed result when cleanup subsequently fails.
type PublicationError struct {
	Result PublicationResult
	Cause  error
}

// Error returns the underlying failure without inferring rollback.
func (err *PublicationError) Error() string {
	if err.Cause != nil {
		return err.Cause.Error()
	}
	return publicationFailure
}

// Unwrap retains cancellation, backend and close-error classification.
func (err *PublicationError) Unwrap() error { return err.Cause }

// PublicationCommitted lets enrichment policy observe a commit without importing query service internals.
func (err *PublicationError) PublicationCommitted() bool { return err.Result.Committed }

// validate checks shape before either backend or overlay can become visible.
func (value Publication) validate() error {
	switch value.Mode {
	case PublicationRebuiltRevision:
		if value.Backend == nil || value.Facts != nil {
			return errPublicationPayload
		}
	case PublicationQueryOverlay:
		if value.Facts == nil {
			return errPublicationPayload
		}
	default:
		return fmt.Errorf(publicationInvalidMode, value.Mode)
	}
	return nil
}
