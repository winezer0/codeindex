package queryserv

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/graph/graphquery/edgeidentity"
	graphscope "github.com/winezer0/codeindex/scope"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/contenthash"
)

const (
	pathArchiveSnapshotVersion = "path-archive-snapshot/v1"
	pathArchiveBodyVersion     = 1
)

// PathArchive is the result storage port. Its connections and transactions are independent of graph read leases.
type PathArchive interface {
	Publish(context.Context, graph_store.PathArchiveScope, []graph_store.ArchivedPath, func([]byte, []byte) (bool, error)) error
	Read(context.Context, graph_store.PathArchiveScope, []string) ([]graph_store.ArchivedPathLookup, error)
}

type retainedPathArchive interface {
	PublishRetained(context.Context, string, graph_store.PathArchiveScope, []graph_store.ArchivedPath, func([]byte, []byte) (bool, error)) error
	ReleasePathHolds(context.Context, string) error
}

var _ toolscontract.ArchivedPathReader = (*Session)(nil)
var _ toolscontract.ArchivedPathHoldReleaser = (*Session)(nil)

type archivedPathBody struct {
	Version int                     `json:"version"`
	Path    toolscontract.GraphPath `json:"path"`
}

// publishArchivedPaths validates selected paths and returns their original IDs after commit.
func (s *Service) publishArchivedPaths(ctx context.Context, request toolscontract.ResultReferenceRequest) (toolscontract.ResultReferences, error) {
	if len(request.EndpointIDs) != 0 || len(request.Paths) == 0 {
		return toolscontract.ResultReferences{}, graph_store.ErrArchiveInput
	}
	reader, ok := s.persistedStore.(graph_store.DurableSnapshotReader)
	if !ok || s.pathArchive == nil {
		return toolscontract.ResultReferences{}, toolscontract.ErrCapabilityUnavailable
	}
	base, err := reader.DurableSnapshotContext(ctx)
	if err != nil {
		return toolscontract.ResultReferences{}, err
	}
	scope, err := archiveScope(base, s.archiveOverlay)
	if err != nil {
		return toolscontract.ResultReferences{}, err
	}
	paths := make([]graph_store.ArchivedPath, len(request.Paths))
	ids := make([]string, len(paths))
	for i, path := range request.Paths {
		paths[i], err = encodeArchivedPath(path)
		if err != nil {
			return toolscontract.ResultReferences{}, err
		}
		ids[i] = paths[i].ID
	}
	if request.ArchiveOwner == "" {
		err = s.pathArchive.Publish(ctx, scope, paths, sameArchivedPath)
	} else if archive, ok := s.pathArchive.(retainedPathArchive); ok {
		err = archive.PublishRetained(ctx, request.ArchiveOwner, scope, paths, sameArchivedPath)
	} else {
		err = toolscontract.ErrCapabilityUnavailable
	}
	if err != nil {
		return toolscontract.ResultReferences{}, archiveError(err)
	}
	return toolscontract.ResultReferences{ArchiveScope: &scope, ArchivedPaths: ids}, nil
}

// ReleaseArchivedPathHolds allows a completed owner to enter ordinary archive retention.
func (s *Session) ReleaseArchivedPathHolds(ctx context.Context, owner string) error {
	if s == nil {
		return ErrSessionClosed
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return ErrSessionClosed
	}
	archive, ok := s.pathArchive.(retainedPathArchive)
	if !ok {
		return toolscontract.ErrCapabilityUnavailable
	}
	return archiveError(archive.ReleasePathHolds(ctx, owner))
}

// archiveScope binds the persisted graph, content of its detached overlay and interpreting contracts.
func archiveScope(base graph_store.DurableSnapshot, overlay *graphquery.EnrichedFactSet) (graph_store.PathArchiveScope, error) {
	if base.InstanceID == "" || base.Generation == "" {
		return graph_store.PathArchiveScope{}, toolscontract.ErrRevisionMismatch
	}
	overlayID := ""
	if overlay != nil {
		facts := *overlay
		facts.Revision = "" // The durable generation anchors the base across live leases and process restarts.
		var err error
		overlayID, err = graphquery.EnrichedFactIdentity(&facts)
		if err != nil {
			return graph_store.PathArchiveScope{}, err
		}
	}
	key := edgeidentity.Sequence(pathArchiveSnapshotVersion, base.InstanceID, base.Generation,
		analysiscontract.Current(0).CacheKey(), toolscontract.QueryContractVersion,
		strconv.Itoa(graphscope.IdentityVersion), basetypes.NativeIdentityVersion, overlayID)
	return graph_store.PathArchiveScope{Graph: base, SnapshotID: contenthash.FullHex([]byte(key))}, nil
}

// encodeArchivedPath retains the query DTO and rejects an incomplete or contradictory identity.
func encodeArchivedPath(path toolscontract.GraphPath) (graph_store.ArchivedPath, error) {
	if path.Truncated {
		return graph_store.ArchivedPath{}, graph_store.ErrArchiveInput
	}
	id, err := toolscontract.EvidencePathID(path)
	if err != nil {
		return graph_store.ArchivedPath{}, err
	}
	if path.ID != "" && path.ID != id {
		return graph_store.ArchivedPath{}, toolscontract.ErrRevisionMismatch
	}
	path.ID = id
	encoded, err := json.Marshal(archivedPathBody{Version: pathArchiveBodyVersion, Path: path})
	return graph_store.ArchivedPath{ID: id, Data: encoded}, err
}

// decodeArchivedPath reads one exact version and recomputes the stored path identity.
func decodeArchivedPath(encoded []byte, expectedID string) (toolscontract.GraphPath, error) {
	d := json.NewDecoder(bytes.NewReader(encoded))
	d.UseNumber()
	var body archivedPathBody
	if err := d.Decode(&body); err != nil {
		return toolscontract.GraphPath{}, err
	}
	if body.Version != pathArchiveBodyVersion || body.Path.Truncated {
		return toolscontract.GraphPath{}, graph_store.ErrArchiveInput
	}
	if err := d.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return toolscontract.GraphPath{}, graph_store.ErrArchiveInput
	}
	id, err := toolscontract.EvidencePathID(body.Path)
	if err != nil {
		return toolscontract.GraphPath{}, err
	}
	if body.Path.ID != id || expectedID != "" && expectedID != id {
		return toolscontract.GraphPath{}, toolscontract.ErrRevisionMismatch
	}
	return body.Path, nil
}

// sameArchivedPath compares canonical path contents, including complete edge identity, before reusing a row.
func sameArchivedPath(existing, incoming []byte) (bool, error) {
	left, err := decodeArchivedPath(existing, "")
	if err != nil {
		return false, err
	}
	right, err := decodeArchivedPath(incoming, "")
	if err != nil {
		return false, err
	}
	return toolscontract.SameEvidencePath(left, right)
}

// ReadArchivedPaths restores a batch without a live graph lease or a newly resolved model reference.
func (s *Session) ReadArchivedPaths(ctx context.Context, scope graph_store.PathArchiveScope, ids []string) ([]toolscontract.ArchivedPathResult, error) {
	if s == nil {
		return nil, ErrSessionClosed
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return nil, ErrSessionClosed
	}
	if s.pathArchive == nil {
		return nil, toolscontract.ErrCapabilityUnavailable
	}
	return readArchivedPaths(ctx, s.pathArchive, scope, ids)
}

// readArchivedPaths validates the ordered archive response and decodes the original path projections.
func readArchivedPaths(ctx context.Context, archive PathArchive, scope graph_store.PathArchiveScope, ids []string) ([]toolscontract.ArchivedPathResult, error) {
	stored, err := archive.Read(ctx, scope, ids)
	if err != nil {
		return nil, archiveError(err)
	}
	if len(stored) != len(ids) {
		return nil, toolscontract.ErrRevisionMismatch
	}
	results := make([]toolscontract.ArchivedPathResult, len(ids))
	for i, item := range stored {
		if item.ID != ids[i] {
			return nil, toolscontract.ErrRevisionMismatch
		}
		results[i] = toolscontract.ArchivedPathResult{ID: item.ID, Err: item.Err}
		if item.Err == nil {
			results[i].Path, results[i].Err = decodeArchivedPath(item.Data, item.ID)
		}
	}
	return results, nil
}

// archiveError preserves storage detail while reporting stale graph snapshots with the query contract error.
func archiveError(err error) error {
	if errors.Is(err, graph_store.ErrArchiveRevision) {
		return fmt.Errorf("%w: %w", toolscontract.ErrRevisionMismatch, err)
	}
	return err
}

// PathArchiveAvailable reports whether this session has a configured durable result owner.
func (s *Session) PathArchiveAvailable(ctx context.Context) (bool, error) {
	if s == nil {
		return false, ErrSessionClosed
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return false, ErrSessionClosed
	}
	return s.pathArchive != nil, nil
}
