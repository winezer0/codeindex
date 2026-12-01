package indexer

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/graphcopy"
)

type metaOwnerStats struct {
	Records, NilMaps, EmptyMaps, Entries int
	SizeHistogram                        map[int]int
	Keys, Types                          map[string]int
	CopiedTypes, SharedTypes             map[string]int
}

type metaAliasKey struct {
	Kind    string
	Pointer uintptr
}
type metaAliasObservation struct{ FirstOwner, LastOwner, Occurrences int }
type metaOwnershipStats struct {
	Nodes, Edges                                                       metaOwnerStats
	Maps, MutableSlices                                                map[metaAliasKey]metaAliasObservation
	MapOccurrences, MapWithinOwnerRepeats, MapAcrossOwnerRepeats       int
	SliceOccurrences, SliceWithinOwnerRepeats, SliceAcrossOwnerRepeats int
}

type metaOwnershipReport struct {
	Status, Mode, ArtifactHash, SourceHash                                                  string
	Input, After                                                                            replayGraphIdentity
	Nodes, Edges                                                                            metaOwnerStats
	UniqueMaps, MapOccurrences, MapWithinOwnerRepeats, MapAcrossOwnerRepeats                int
	UniqueMutableSlices, SliceOccurrences, SliceWithinOwnerRepeats, SliceAcrossOwnerRepeats int
	Measurements                                                                            []replayMeasurement
	ImmutableInputVerified, ImmutableSourceVerified                                         bool
}

// newMetaOwnerStats initializes aggregate counters without exposing model identities or addresses.
func newMetaOwnerStats() metaOwnerStats {
	return metaOwnerStats{SizeHistogram: map[int]int{}, Keys: map[string]int{}, Types: map[string]int{}, CopiedTypes: map[string]int{}, SharedTypes: map[string]int{}}
}

// newMetaOwnershipStats keeps pointer observations local to one frozen graph inspection.
func newMetaOwnershipStats() *metaOwnershipStats {
	return &metaOwnershipStats{Nodes: newMetaOwnerStats(), Edges: newMetaOwnerStats(), Maps: map[metaAliasKey]metaAliasObservation{}, MutableSlices: map[metaAliasKey]metaAliasObservation{}}
}

// observeMetaAlias counts physical repeats without using pointers as persistent fact identities.
func observeMetaAlias(seen map[metaAliasKey]metaAliasObservation, key metaAliasKey, owner int) (within, across bool) {
	old, exists := seen[key]
	if !exists {
		seen[key] = metaAliasObservation{FirstOwner: owner, LastOwner: owner, Occurrences: 1}
		return false, false
	}
	old.Occurrences++
	within = old.LastOwner == owner
	across = old.FirstOwner != owner
	old.LastOwner = owner
	seen[key] = old
	return within, across
}

// inspectMetaRoot counts each graph object's independent metadata ownership boundary.
func inspectMetaRoot(stats *metaOwnershipStats, group *metaOwnerStats, meta map[string]any, owner int) error {
	group.Records++
	if meta == nil {
		group.NilMaps++
		return nil
	}
	if len(meta) == 0 {
		group.EmptyMaps++
	}
	group.Entries += len(meta)
	group.SizeHistogram[len(meta)]++
	for key, value := range meta {
		group.Keys[key]++
		group.Types[fmt.Sprintf("%T", value)]++
	}
	return inspectMetaValue(stats, group, meta, owner, 0)
}

// inspectMetaValue follows exactly the container types copied by graphcopy.CloneMeta.
func inspectMetaValue(stats *metaOwnershipStats, group *metaOwnerStats, value any, owner, depth int) error {
	if depth > 128 {
		return fmt.Errorf("metadata ownership nesting exceeds limit")
	}
	kind := fmt.Sprintf("%T", value)
	copied := true
	switch typed := value.(type) {
	case map[string]any:
		if typed == nil {
			return nil
		}
		within, across := observeMetaAlias(stats.Maps, metaAliasKey{kind, uintptr(reflect.ValueOf(typed).UnsafePointer())}, owner)
		stats.MapOccurrences++
		if within {
			stats.MapWithinOwnerRepeats++
		}
		if across {
			stats.MapAcrossOwnerRepeats++
		}
		for _, child := range typed {
			if err := inspectMetaValue(stats, group, child, owner, depth+1); err != nil {
				return err
			}
		}
	case map[string]string:
		if typed == nil {
			return nil
		}
		within, across := observeMetaAlias(stats.Maps, metaAliasKey{kind, uintptr(reflect.ValueOf(typed).UnsafePointer())}, owner)
		stats.MapOccurrences++
		if within {
			stats.MapWithinOwnerRepeats++
		}
		if across {
			stats.MapAcrossOwnerRepeats++
		}
	case []any:
		inspectMetaSlice(stats, kind, reflect.ValueOf(typed), owner)
		for _, child := range typed {
			if err := inspectMetaValue(stats, group, child, owner, depth+1); err != nil {
				return err
			}
		}
	case []map[string]any:
		inspectMetaSlice(stats, kind, reflect.ValueOf(typed), owner)
		for _, child := range typed {
			if err := inspectMetaValue(stats, group, child, owner, depth+1); err != nil {
				return err
			}
		}
	case []string:
		inspectMetaSlice(stats, kind, reflect.ValueOf(typed), owner)
	case []basetypes.CandidateEvidence:
		inspectMetaSlice(stats, kind, reflect.ValueOf(typed), owner)
		for _, candidate := range typed {
			inspectMetaSlice(stats, "[]basetypes.CandidateSupport", reflect.ValueOf(candidate.Supports), owner)
		}
	default:
		copied = false
	}
	if copied {
		group.CopiedTypes[kind]++
	} else {
		group.SharedTypes[kind]++
	}
	return nil
}

// inspectMetaSlice ignores empty slices because they have no mutable observed elements to alias.
func inspectMetaSlice(stats *metaOwnershipStats, kind string, value reflect.Value, owner int) {
	if value.Len() == 0 {
		return
	}
	within, across := observeMetaAlias(stats.MutableSlices, metaAliasKey{kind, value.Pointer()}, owner)
	stats.SliceOccurrences++
	if within {
		stats.SliceWithinOwnerRepeats++
	}
	if across {
		stats.SliceAcrossOwnerRepeats++
	}
}

// TestMetaOwnershipDiagnostic explicitly inspects fixed graph metadata without changing production paths.
func TestMetaOwnershipDiagnostic(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping explicit external metadata ownership inspection in short mode")
	}
	root, output := os.Getenv("CODEINDEX_META_OWNERSHIP_ROOT"), os.Getenv("CODEINDEX_META_OWNERSHIP_OUTPUT")
	if root == "" && output == "" {
		t.Skip("requires explicit external metadata ownership source and output")
	}
	require.NotEmpty(t, root)
	require.NotEmpty(t, output)
	root, err := filepath.Abs(root)
	require.NoError(t, err)
	output, err = filepath.Abs(output)
	require.NoError(t, err)
	require.NoError(t, replayValidatePaths(root, output))
	require.NoError(t, os.Mkdir(output, 0700))
	artifact := os.Getenv("CODEINDEX_META_OWNERSHIP_INPUT")
	var fixture *replayFixture
	mode := "direct_capture"
	if artifact != "" {
		fixture = replayLoadArtifact(t, root, artifact)
		mode = "loaded_artifact"
	} else {
		fixture = replayCapture(t, root)
	}
	artifactHash, err := replayArtifactIdentity(artifact)
	require.NoError(t, err)
	nodes, err := graph_store.ReadAllNodesStrict(t.Context(), fixture.Graph)
	require.NoError(t, err)
	edges, err := graph_store.ReadAllEdgesStrict(t.Context(), fixture.Graph)
	require.NoError(t, err)
	stats := newMetaOwnershipStats()
	owner := 0
	for _, node := range nodes {
		if node != nil {
			owner++
			require.NoError(t, inspectMetaRoot(stats, &stats.Nodes, node.Meta, owner))
		}
	}
	for _, edge := range edges {
		if edge != nil {
			owner++
			require.NoError(t, inspectMetaRoot(stats, &stats.Edges, edge.Meta, owner))
		}
	}
	report := metaOwnershipReport{Status: "running", Mode: mode, ArtifactHash: artifactHash, SourceHash: fixture.SourceHash, Input: fixture.Identity, Nodes: stats.Nodes, Edges: stats.Edges, UniqueMaps: len(stats.Maps), MapOccurrences: stats.MapOccurrences, MapWithinOwnerRepeats: stats.MapWithinOwnerRepeats, MapAcrossOwnerRepeats: stats.MapAcrossOwnerRepeats, UniqueMutableSlices: len(stats.MutableSlices), SliceOccurrences: stats.SliceOccurrences, SliceWithinOwnerRepeats: stats.SliceWithinOwnerRepeats, SliceAcrossOwnerRepeats: stats.SliceAcrossOwnerRepeats}
	// Discard diagnostic pointer tables before measuring the existing clone operation.
	stats = nil
	runtime.GC()
	for _, group := range []struct {
		name string
		copy func()
	}{
		{"node-meta", func() {
			for _, node := range nodes {
				if node != nil {
					copy := graphcopy.CloneMeta(node.Meta)
					runtime.KeepAlive(copy)
				}
			}
		}},
		{"edge-meta", func() {
			for _, edge := range edges {
				if edge != nil {
					copy := graphcopy.CloneMeta(edge.Meta)
					runtime.KeepAlive(copy)
				}
			}
		}},
	} {
		for iteration := 1; iteration <= 2; iteration++ {
			record, err := replayMeasure(replayMeasurementSpec{Output: output, Stage: group.name, Iteration: iteration}, func() error { group.copy(); return nil })
			require.NoError(t, err)
			report.Measurements = append(report.Measurements, record)
			t.Logf("META %s %d elapsed_ns=%d allocated=%d allocations=%d", group.name, iteration, record.ElapsedNS, record.AllocatedBytes, record.Allocations)
		}
	}
	report.After, err = replayGraphHash(t.Context(), fixture.Graph)
	require.NoError(t, err)
	require.Equal(t, report.Input, report.After)
	report.ImmutableInputVerified = true
	afterSource, err := replaySourceHash(root)
	require.NoError(t, err)
	require.Equal(t, fixture.SourceHash, afterSource)
	report.ImmutableSourceVerified = true
	afterArtifact, err := replayArtifactIdentity(artifact)
	require.NoError(t, err)
	require.Equal(t, artifactHash, afterArtifact)
	report.Status = "completed"
	require.NoError(t, replayWriteJSON(filepath.Join(output, "metadata.json"), report))
	t.Logf("META roots=%d maps=%d repeats_within=%d across=%d mutable_slices=%d", statsRecordCount(report), report.MapOccurrences, report.MapWithinOwnerRepeats, report.MapAcrossOwnerRepeats, report.SliceOccurrences)
}

// statsRecordCount returns the number of independent node and edge ownership boundaries.
func statsRecordCount(report metaOwnershipReport) int {
	return report.Nodes.Records + report.Edges.Records
}
