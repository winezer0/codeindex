package resultrefs

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/shortref"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

func TestPublishedReferenceLeaseProtectsCapacityAcrossConnections(t *testing.T) {
	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "results.sqlite")
	limits := Limits{Entries: 1, IdentityBytes: 16384, Retention: time.Minute}
	now := time.Now()
	open := func() *Registry {
		registry, err := Open(ctx, file, limits)
		require.NoError(t, err)
		registry.now = func() time.Time { return now }
		t.Cleanup(func() { require.NoError(t, registry.Close()) })
		return registry
	}
	reader, publisher := open(), open()
	result, err := publisher.PublishResultRefs(ctx, toolscontract.ResultReferenceRequest{Snapshot: "view", Paths: []toolscontract.GraphPath{{NodeIDs: []string{"first"}}}})
	require.NoError(t, err)
	entry := result.Paths[0]
	lookup := toolscontract.ReferenceLookup{Kind: shortref.Path, Reference: entry.Reference}
	missing := lookup
	missing.Reference.Value = "P2"
	now = now.Add(limits.Retention / 2)
	_, err = reader.LeaseResultRefs(ctx, entry.Reference.Scope, []toolscontract.ReferenceLookup{lookup, missing})
	require.ErrorIs(t, err, ErrUnavailable)
	lease, err := reader.LeaseResultRefs(ctx, entry.Reference.Scope, []toolscontract.ReferenceLookup{lookup, lookup})
	require.NoError(t, err)
	each, err := publisher.LeaseResultRefs(ctx, entry.Reference.Scope, []toolscontract.ReferenceLookup{lookup})
	require.NoError(t, err)

	now = now.Add(limits.Retention / 2)
	require.True(t, now.Before(lease.ExpiresAt()))
	next := toolscontract.ResultReferenceRequest{Snapshot: "view", Paths: []toolscontract.GraphPath{{NodeIDs: []string{"next"}}}}
	_, err = publisher.PublishResultRefs(ctx, next)
	require.ErrorIs(t, err, ErrCapacity)
	got, err := publisher.ResolveRefs(ctx, entry.Reference.Scope, []toolscontract.ReferenceLookup{lookup})
	require.NoError(t, err)
	require.Equal(t, []toolscontract.ReferenceBinding{entry}, got)
	require.NoError(t, lease.Release(ctx))
	require.NoError(t, lease.Release(ctx))
	_, err = publisher.PublishResultRefs(ctx, next)
	require.ErrorIs(t, err, ErrCapacity)
	require.NoError(t, each.Release(ctx))
	replacement, err := publisher.PublishResultRefs(ctx, next)
	require.NoError(t, err)
	require.Equal(t, "P2", replacement.Paths[0].Reference.Value)
	got, err = publisher.ResolveRefs(ctx, entry.Reference.Scope, []toolscontract.ReferenceLookup{lookup})
	require.NoError(t, err)
	require.ErrorIs(t, got[0].Err, ErrUnavailable)

	now = now.Add(limits.Retention / 2)
	second := replacement.Paths[0].Reference
	orphan, err := reader.LeaseResultRefs(ctx, second.Scope, []toolscontract.ReferenceLookup{{Reference: second, Kind: shortref.Path}})
	require.NoError(t, err)
	now = now.Add(limits.Retention / 2)
	_, err = publisher.PublishResultRefs(ctx, toolscontract.ResultReferenceRequest{Snapshot: "view", Paths: []toolscontract.GraphPath{{NodeIDs: []string{"after-crash"}}}})
	require.ErrorIs(t, err, ErrCapacity)
	now = orphan.ExpiresAt()
	_, err = publisher.PublishResultRefs(ctx, toolscontract.ResultReferenceRequest{Snapshot: "view", Paths: []toolscontract.GraphPath{{NodeIDs: []string{"after-crash"}}}})
	require.NoError(t, err)
}
