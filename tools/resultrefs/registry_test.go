package resultrefs

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/shortref"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestRegistryBatchResolution preserves order and exact kinds across bounded SQL reads.
func TestRegistryBatchResolution(t *testing.T) {
	ctx := t.Context()
	registry, err := Open(ctx, ":memory:", Limits{Entries: 300, IdentityBytes: 65536, Retention: time.Minute})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, registry.Close()) })
	paths := make([]toolscontract.GraphPath, 260)
	for i := range paths {
		paths[i] = toolscontract.GraphPath{NodeIDs: []string{fmt.Sprintf("node-%d", i)}}
	}
	published, err := registry.PublishResultRefs(ctx, toolscontract.ResultReferenceRequest{Snapshot: "view", Paths: paths})
	require.NoError(t, err)
	requests := make([]toolscontract.ReferenceLookup, 0, len(paths)+4)
	for i := len(paths) - 1; i >= 0; i-- {
		requests = append(requests, toolscontract.ReferenceLookup{Reference: published.Paths[i].Reference, Kind: shortref.Path})
	}
	first := requests[0]
	wrongKind := first
	wrongKind.Kind, wrongKind.Reference.Value = shortref.Endpoint, "U"+first.Reference.Value[1:]
	foreign := first
	foreign.Reference.Scope.Snapshot = "other"
	malformed := first
	malformed.Reference.Value = "P0"
	requests = append(requests, first, wrongKind, foreign, malformed)
	results, err := registry.ResolveRefs(ctx, first.Reference.Scope, requests)
	require.NoError(t, err)
	require.Len(t, results, len(requests))
	for i, binding := range results[:len(paths)] {
		require.Equal(t, published.Paths[len(paths)-1-i], binding)
	}
	require.Equal(t, results[0], results[len(paths)])
	require.ErrorIs(t, results[len(paths)+1].Err, ErrUnavailable)
	require.ErrorIs(t, results[len(paths)+2].Err, toolscontract.ErrRevisionMismatch)
	require.ErrorIs(t, results[len(paths)+3].Err, shortref.ErrInvalid)
}

// TestRegistryRetention verifies persistence, capacity rollback and expiry without ID reuse.
func TestRegistryRetention(t *testing.T) {
	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "results.sqlite")
	limits := Limits{Entries: 2, IdentityBytes: 16384, Retention: time.Minute}
	r, err := Open(ctx, file, limits)
	require.NoError(t, err)
	now := time.Now()
	r.now = func() time.Time { return now }
	path := toolscontract.GraphPath{
		NodeIDs: []string{"a", "b"},
		Edges:   []toolscontract.EdgeInfo{{From: "a", To: "b", Kind: basetypes.EdgeCalls, Line: 12}},
	}
	other := toolscontract.CloneGraphPath(path)
	other.Edges[0].Line = 13
	endpoint := (basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "target"}).ToNodeID()
	rejected := toolscontract.ResultReferenceRequest{Snapshot: "view-a", Paths: []toolscontract.GraphPath{path, other}, EndpointIDs: []string{endpoint}}
	_, err = r.PublishResultRefs(ctx, rejected)
	require.ErrorIs(t, err, ErrCapacity)
	request := toolscontract.ResultReferenceRequest{Snapshot: "view-a", Paths: []toolscontract.GraphPath{path, path, other}}
	registered, err := r.PublishResultRefs(ctx, request)
	require.NoError(t, err)
	first := registered.Paths[0]
	require.Equal(t, "P1", first.Reference.Value)
	require.Equal(t, first, registered.Paths[1])
	require.Equal(t, "P2", registered.Paths[2].Reference.Value)
	require.NotEqual(t, first.CanonicalID, registered.Paths[2].CanonicalID)
	require.NoError(t, r.Close())

	r, err = Open(ctx, file, limits)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, r.Close()) })
	r.now = func() time.Time { return now }
	require.Equal(t, first.Reference.Scope.Namespace, r.Namespace())
	lookups := []toolscontract.ReferenceLookup{{Reference: first.Reference, Kind: shortref.Path}}
	results, err := r.ResolveRefs(ctx, first.Reference.Scope, lookups)
	require.NoError(t, err)
	require.Equal(t, []toolscontract.ReferenceBinding{first}, results)
	now = now.Add(time.Minute)
	results, err = r.ResolveRefs(ctx, first.Reference.Scope, lookups)
	require.NoError(t, err)
	require.ErrorIs(t, results[0].Err, ErrUnavailable)
	registered, err = r.PublishResultRefs(ctx, toolscontract.ResultReferenceRequest{Snapshot: "view-a", EndpointIDs: []string{endpoint}})
	require.NoError(t, err)
	require.Equal(t, "U3", registered.Endpoints[0].Reference.Value)
	require.Equal(t, endpoint, registered.Endpoints[0].CanonicalID)
}

// TestRegistryRejectsInvalidResults verifies capacity, snapshot and main-store boundaries.
func TestRegistryRejectsInvalidResults(t *testing.T) {
	ctx := t.Context()
	limits := Limits{Entries: 2, IdentityBytes: 1, Retention: time.Minute}
	_, err := Open(ctx, ":memory:", Limits{})
	require.ErrorIs(t, err, ErrLimits)
	path := filepath.Join(t.TempDir(), "graph.sqlite")
	graph, err := graph_sqlite.Open(path)
	require.NoError(t, err)
	require.NoError(t, graph.Close())
	_, err = Open(ctx, path, limits)
	require.ErrorIs(t, err, ErrGraphDatabase)

	registry, err := Open(ctx, ":memory:", limits)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, registry.Close()) })
	_, err = registry.PublishResultRefs(ctx, toolscontract.ResultReferenceRequest{})
	require.ErrorIs(t, err, toolscontract.ErrRevisionMismatch)
	_, err = registry.PublishResultRefs(ctx, toolscontract.ResultReferenceRequest{Snapshot: "s", EndpointIDs: []string{"unverified"}})
	require.ErrorIs(t, err, ErrEndpoint)
	_, err = registry.PublishResultRefs(ctx, toolscontract.ResultReferenceRequest{Snapshot: "s", Paths: []toolscontract.GraphPath{{}}})
	require.Error(t, err)
	_, err = registry.PublishResultRefs(ctx, toolscontract.ResultReferenceRequest{Snapshot: "s", Paths: []toolscontract.GraphPath{{NodeIDs: []string{"id"}, Truncated: true}}})
	require.ErrorIs(t, err, ErrIncompletePath)
	_, err = registry.PublishResultRefs(ctx, toolscontract.ResultReferenceRequest{Snapshot: "s", Paths: []toolscontract.GraphPath{{NodeIDs: []string{"id"}}}})
	require.ErrorIs(t, err, ErrCapacity)
	_, err = registry.ResolveRefs(ctx, toolscontract.ReferenceScope{Namespace: "different", Snapshot: "s"}, nil)
	require.ErrorIs(t, err, toolscontract.ErrRevisionMismatch)
}
