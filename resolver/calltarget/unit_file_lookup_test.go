package calltarget

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// legacyFileOwnerForUnit freezes the complete former scan without consulting the unit index.
func legacyFileOwnerForUnit(ctx *ResolverContext, unit string) *basetypes.Node {
	if ctx == nil || unit == "" {
		return nil
	}
	var owner *basetypes.Node
	for _, node := range ctx.nodeByID {
		if node == nil || node.Kind != basetypes.KindFile || node.UnitID != unit {
			continue
		}
		if owner != nil && owner.ID != node.ID {
			return nil
		}
		owner = node
	}
	return owner
}

// unitLookupNode supplies complete observable fields while keeping unit strings opaque to the lookup.
func unitLookupNode(id, unit string, kind basetypes.NodeKind) *basetypes.Node {
	return &basetypes.Node{ID: id, Kind: kind, UnitID: unit, Name: "source.go", FilePath: "source.go",
		Language: basetypes.LanguageGo, ScopeID: "scope", ProjectID: "project", StartLine: 1,
		Meta: map[string]any{"nested": map[string]any{"value": "unchanged"}}}
}

// unitLookupContext models the constructor's last-ID-wins map and occurrence-preserving file buckets.
func unitLookupContext(nodes []*basetypes.Node) *ResolverContext {
	ctx := &ResolverContext{nodeByID: make(map[string]*basetypes.Node), filesByUnit: make(map[string][]*basetypes.Node)}
	for _, node := range nodes {
		if node == nil {
			continue
		}
		ctx.nodeByID[node.ID] = node
		if node.Kind == basetypes.KindFile && node.UnitID != "" {
			ctx.filesByUnit[node.UnitID] = append(ctx.filesByUnit[node.UnitID], node)
		}
	}
	return ctx
}

// compareUnitFileOwner asserts the complete result and its borrowed pointer against the old scan.
func compareUnitFileOwner(t testing.TB, ctx *ResolverContext, unit string) *basetypes.Node {
	t.Helper()
	want, got := legacyFileOwnerForUnit(ctx, unit), ctx.fileOwnerForUnit(unit)
	require.Equal(t, want, got)
	if want != nil {
		require.Same(t, want, got)
	}
	return got
}

// TestUnitFileLookupBoundaries preserves exact units, distinct-ID ambiguity, and all legacy nil cases.
func TestUnitFileLookupBoundaries(t *testing.T) {
	for _, name := range []string{"one file", "nil context", "nil maps", "nil node", "empty unit", "opaque unit", "raw whitespace", "case mismatch", "nonfile", "other unit", "different scopes", "same ID repeated", "empty ID", "stale hint", "nil hint", "missing bucket"} {
		t.Run(name, func(t *testing.T) {
			file, unit := unitLookupNode("file", "unit", basetypes.KindFile), "unit"
			ctx := unitLookupContext([]*basetypes.Node{file})
			want := file
			switch name {
			case "nil context":
				ctx, want = nil, nil
			case "nil maps":
				ctx, want = &ResolverContext{}, nil
			case "nil node":
				ctx.nodeByID["nil"] = nil
			case "empty unit":
				unit, want = "", nil
			case "opaque unit":
				file.UnitID, unit = "not-a-code-unit::value", "not-a-code-unit::value"
				ctx = unitLookupContext([]*basetypes.Node{file})
			case "raw whitespace":
				file.UnitID, unit = " unit ", " unit "
				ctx = unitLookupContext([]*basetypes.Node{file})
			case "case mismatch":
				unit, want = "UNIT", nil
			case "nonfile":
				file.Kind, want = basetypes.KindType, nil
			case "other unit":
				unit, want = "missing", nil
			case "different scopes":
				other := unitLookupNode("other", unit, basetypes.KindFile)
				other.ScopeID = "other-scope"
				ctx, want = unitLookupContext([]*basetypes.Node{file, other}), nil
			case "same ID repeated":
				ctx.filesByUnit[unit] = append(ctx.filesByUnit[unit], file, file)
			case "empty ID":
				file.ID = ""
				ctx = unitLookupContext([]*basetypes.Node{file})
			case "stale hint":
				ctx.filesByUnit[unit] = append(ctx.filesByUnit[unit], unitLookupNode("missing", unit, basetypes.KindFile))
			case "nil hint":
				ctx.filesByUnit[unit] = append(ctx.filesByUnit[unit], nil)
			case "missing bucket":
				ctx, want = unitLookupContext(nil), nil
			}
			require.Equal(t, want, compareUnitFileOwner(t, ctx, unit))
			if ctx != nil {
				ctx.filesByUnit = nil
				require.Equal(t, want, compareUnitFileOwner(t, ctx, unit))
			}
		})
	}
}

// TestUnitFileLookupCurrentObject keeps the current map value authoritative over old or duplicate hints.
func TestUnitFileLookupCurrentObject(t *testing.T) {
	old := unitLookupNode("same", "first", basetypes.KindFile)
	current := unitLookupNode("same", "second", basetypes.KindFile)
	current.Name = "replacement.go"
	ctx := unitLookupContext([]*basetypes.Node{old, current, old, current})
	require.Nil(t, compareUnitFileOwner(t, ctx, "first"))
	require.Same(t, current, compareUnitFileOwner(t, ctx, "second"))
	replacement := *current
	replacement.Name = "current-object.go"
	ctx.nodeByID[current.ID] = &replacement
	require.Same(t, &replacement, compareUnitFileOwner(t, ctx, "second"))
	replacement.Kind = basetypes.KindFunction
	require.Nil(t, compareUnitFileOwner(t, ctx, "second"))
	delete(ctx.nodeByID, replacement.ID)
	require.Nil(t, compareUnitFileOwner(t, ctx, "second"))
}

// TestUnitFileLookupDifferential compares seeded duplicate-ID snapshots with full-scan results for every unit.
func TestUnitFileLookupDifferential(t *testing.T) {
	random := rand.New(rand.NewSource(18))
	units := []string{"", "unit", "other", " unit ", "opaque::value"}
	for range 96 {
		var nodes []*basetypes.Node
		for range 64 {
			kind := basetypes.KindFile
			if random.Intn(3) == 0 {
				kind = basetypes.KindFunction
			}
			node := unitLookupNode(fmt.Sprintf("id-%d", random.Intn(32)), units[random.Intn(len(units))], kind)
			node.Name, node.ScopeID = fmt.Sprintf("name-%d", random.Intn(100)), fmt.Sprintf("scope-%d", random.Intn(3))
			nodes = append(nodes, node)
		}
		ctx := unitLookupContext(nodes)
		for _, unit := range units {
			compareUnitFileOwner(t, ctx, unit)
		}
	}
}

type unitFileSnapshotReader struct {
	graph_store.ContextReader
	nodes []*basetypes.Node
}

// AllNodesContext exposes duplicate occurrences to the actual constructor without changing their identities.
func (reader unitFileSnapshotReader) AllNodesContext(ctx context.Context) ([]*basetypes.Node, error) {
	return append([]*basetypes.Node(nil), reader.nodes...), ctx.Err()
}

// TestUnitFileLookupConstructorDuplicates verifies the production bucket construction handles last-ID-wins snapshots.
func TestUnitFileLookupConstructorDuplicates(t *testing.T) {
	old := unitLookupNode("duplicate", "old", basetypes.KindFile)
	current := unitLookupNode("duplicate", "new", basetypes.KindFile)
	plain := unitLookupNode("plain", "new", basetypes.KindType)
	reader := unitFileSnapshotReader{ContextReader: newTestStore(), nodes: []*basetypes.Node{old, nil, current, plain}}
	ctx, err := buildResolverContext(t.Context(), reader)
	require.NoError(t, err)
	require.NotNil(t, ctx.filesByUnit)
	require.Nil(t, compareUnitFileOwner(t, ctx, "old"))
	require.Same(t, current, compareUnitFileOwner(t, ctx, "new"))
}

type unitFileWriteProbe struct {
	graph_store.ContextGraphWriter
	readErr, writeErr error
	reads, writes     int
}

// GetNodeContext records the unchanged read-before-write boundary and can fail deterministically.
func (probe *unitFileWriteProbe) GetNodeContext(ctx context.Context, id string) (*basetypes.Node, error) {
	probe.reads++
	if probe.readErr != nil {
		return nil, probe.readErr
	}
	return probe.ContextGraphWriter.GetNodeContext(ctx, id)
}

// AddNodeContext records materialization writes and preserves injected failures.
func (probe *unitFileWriteProbe) AddNodeContext(ctx context.Context, node *basetypes.Node) error {
	probe.writes++
	if probe.writeErr != nil {
		return probe.writeErr
	}
	return probe.ContextGraphWriter.AddNodeContext(ctx, node)
}

// storedUnitFile creates an unscoped canonical file suitable for the existing compatibility store.
func storedUnitFile(name, unit string) *basetypes.Node {
	node := &basetypes.Node{Kind: basetypes.KindFile, Name: name, FilePath: name, Language: basetypes.LanguageGo, UnitID: unit}
	node.InitNodeID()
	return node
}

// TestUnitFileLookupEnsureChanges covers valid insertion, replacement, and borrowed node update entry points.
func TestUnitFileLookupEnsureChanges(t *testing.T) {
	for _, name := range []string{"new file", "same ID replacement", "unit update", "kind update", "nonfile to file", "backend file", "ordinary node"} {
		t.Run(name, func(t *testing.T) {
			store := newTestStore()
			file := storedUnitFile("source.go", "old")
			require.NoError(t, store.AddNodeContext(t.Context(), file))
			ctx := mustBuildResolverContext(t, t.Context(), store)
			probe := &unitFileWriteProbe{ContextGraphWriter: store}
			node := ctx.nodeByID[file.ID]
			switch name {
			case "new file":
				node = storedUnitFile("new.go", "new")
			case "same ID replacement":
				replacement := *node
				replacement.UnitID, replacement.EndLine = "new", 9
				node = &replacement
				require.NoError(t, store.AddNodeContext(t.Context(), node))
			case "unit update":
				node.UnitID = "new"
			case "kind update":
				node.Kind = basetypes.KindType
			case "nonfile to file":
				node = &basetypes.Node{Kind: basetypes.KindType, Name: "local", Language: basetypes.LanguageGo, UnitID: "new"}
				node.InitNodeID()
				require.NoError(t, ensureResolverNode(ctx, probe, node))
				node.Kind = basetypes.KindFile
			case "backend file":
				backend := storedUnitFile("backend.go", "new")
				require.NoError(t, store.AddNodeContext(t.Context(), backend))
				node = &basetypes.Node{ID: backend.ID, Kind: basetypes.KindFunction}
			case "ordinary node":
				node = &basetypes.Node{Kind: basetypes.KindType, Name: "newtype", Language: basetypes.LanguageGo}
				node.InitNodeID()
			}
			require.NoError(t, ensureResolverNode(ctx, probe, node))
			require.Positive(t, probe.reads)
			for _, unit := range []string{"old", "new", "", "missing"} {
				compareUnitFileOwner(t, ctx, unit)
			}
			current := ctx.nodeByID[node.ID]
			if current.Kind == basetypes.KindFile {
				require.Nil(t, ctx.filesByUnit)
				require.Same(t, current, ctx.fileOwnerForUnit(current.UnitID))
			}
			if name == "ordinary node" {
				require.NotNil(t, ctx.filesByUnit)
			}
		})
	}
}

// TestUnitFileLookupEnsureFailures preserves errors and old-scan visibility when a borrowed file was already modified.
func TestUnitFileLookupEnsureFailures(t *testing.T) {
	failure := errors.New("file lookup materialization failed")
	for _, stage := range []string{"read", "write", "cancelled"} {
		t.Run(stage, func(t *testing.T) {
			store := newTestStore()
			file := storedUnitFile("source.go", "old")
			require.NoError(t, store.AddNodeContext(t.Context(), file))
			ctx := mustBuildResolverContext(t, t.Context(), store)
			borrowed := ctx.nodeByID[file.ID]
			borrowed.UnitID = "new"
			probe := &unitFileWriteProbe{ContextGraphWriter: store}
			want := failure
			switch stage {
			case "read":
				probe.readErr = failure
			case "write":
				probe.writeErr = failure
				borrowed = storedUnitFile("new.go", "third")
			case "cancelled":
				cancelled, cancel := context.WithCancel(t.Context())
				cancel()
				ctx.context, want = cancelled, context.Canceled
			}
			err := ensureResolverNode(ctx, probe, borrowed)
			require.ErrorIs(t, err, want)
			require.Equal(t, 1, probe.reads)
			if stage == "write" {
				require.Equal(t, 1, probe.writes)
			} else {
				require.Zero(t, probe.writes)
			}
			require.Nil(t, ctx.filesByUnit)
			require.Nil(t, compareUnitFileOwner(t, ctx, "old"))
			require.Same(t, ctx.nodeByID[file.ID], compareUnitFileOwner(t, ctx, "new"))
			require.Nil(t, compareUnitFileOwner(t, ctx, "third"))
		})
	}
}

// BenchmarkUnitFileLookup compares complete legacy, indexed, and nil-index queries with unrelated graph nodes.
func BenchmarkUnitFileLookup(b *testing.B) {
	for _, count := range []int{1024, 16384} {
		owner := unitLookupNode("owner", "target", basetypes.KindFile)
		nodes := []*basetypes.Node{owner}
		for i := range count {
			nodes = append(nodes, unitLookupNode(fmt.Sprintf("node-%d", i), fmt.Sprintf("unit-%d", i%32), basetypes.KindFunction))
		}
		ctx := unitLookupContext(nodes)
		for _, mode := range []string{"legacy", "indexed", "nil_index"} {
			b.Run(fmt.Sprintf("nodes=%d/%s", count, mode), func(b *testing.B) {
				current := *ctx
				if mode == "nil_index" {
					current.filesByUnit = nil
				}
				b.ReportAllocs()
				for b.Loop() {
					var got *basetypes.Node
					if mode == "legacy" {
						got = legacyFileOwnerForUnit(&current, "target")
					} else {
						got = current.fileOwnerForUnit("target")
					}
					if got != owner {
						b.Fatal("unexpected file owner")
					}
				}
			})
		}
	}
}
