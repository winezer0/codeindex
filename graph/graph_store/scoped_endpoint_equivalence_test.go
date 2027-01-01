package graph_store

import (
	"errors"
	"fmt"
	"math/rand"
	"strconv"
	"testing"

	"github.com/winezer0/parser/basetypes"
)

const (
	scopedEndpointRandomSeed = 613417
	scopedEndpointRandomRuns = 512
	scopedEndpointFuzzLimit  = 2048
	scopedEndpointFuzzEdges  = 64
)

// frozenScopedPersistedEdges provides an uncached native-contract validation oracle.
func frozenScopedPersistedEdges(edges []*basetypes.Edge) error {
	if err := frozenScopedProjectionEdges(edges); err != nil {
		return err
	}
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		if edge.UnresolvedSource != nil || !referenceEndpointID(edge.From) {
			return fmt.Errorf("%w: kind=%s from=%q", ErrPersistedEdgeEndpoint, edge.Kind, edge.From)
		}
		if !referenceEndpointID(edge.To) && !edge.HasUnresolvedTarget() {
			return fmt.Errorf("%w: to=%q", ErrPersistedEdgeEndpoint, edge.To)
		}
	}
	return nil
}

// frozenScopedProjectionEdges freezes the prerequisite projection-error priority.
func frozenScopedProjectionEdges(edges []*basetypes.Edge) error {
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		if basetypes.IsProjectionEdge(edge.Kind) {
			return fmt.Errorf("%w: %s", ErrProjectionEdgePersistence, edge.Kind)
		}
		if edge.Meta != nil && edge.Meta[basetypes.MetaQueryCandidateBranch] == true {
			return fmt.Errorf("%w: query candidate branch", ErrProjectionEdgePersistence)
		}
	}
	return nil
}

// frozenScopedEdgeEndpoints checks node existence using the declared virtual target facts.
func frozenScopedEdgeEndpoints(nodes map[string]*basetypes.Node, edges []*basetypes.Edge) error {
	if err := frozenScopedPersistedEdges(edges); err != nil {
		return err
	}
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		if nodes[edge.From] == nil {
			return fmt.Errorf("%w: kind=%s missing from node %q", ErrPersistedEdgeEndpoint, edge.Kind, edge.From)
		}
		if !edge.HasUnresolvedTarget() && nodes[edge.To] == nil {
			parsed := basetypes.ToNodeFromID(edge.To)
			candidates := make([]string, 0, 2)
			for id, node := range nodes {
				if node != nil && node.Kind == parsed.NodeKind && node.Name == parsed.SymbolName() && node.FilePath == parsed.FilePath {
					candidates = append(candidates, id)
				}
			}
			return fmt.Errorf("%w: kind=%s from=%q missing to node %q candidates=%v", ErrPersistedEdgeEndpoint, edge.Kind, edge.From, edge.To, candidates)
		}
	}
	return nil
}

// referenceEndpointID validates opaque native keys without deriving their meaning.
func referenceEndpointID(id string) bool {
	_, err := basetypes.ParseNativeID(id)
	return err == nil || basetypes.IsResolvedTarget(id)
}

// scopedEndpointNode constructs a canonical function node without external fixtures.
func scopedEndpointNode(name, scopeID string, line int) *basetypes.Node {
	node := &basetypes.Node{
		Kind: basetypes.KindFunction, Name: name, FilePath: name + ".go",
		StartLine: line, StartCol: 1, ScopeID: scopeID,
	}
	node.ID = basetypes.ToNode{
		NodeKind: node.Kind, Name: node.Name, FilePath: node.FilePath,
		StartLine: node.StartLine, StartCol: node.StartCol, ScopeID: scopeID,
		IsResolved: true,
	}.ToNodeID()
	return node
}

// scopedEndpointUnresolved constructs a canonical target that needs no node record.
func scopedEndpointUnresolved(name, scopeID string) string {
	return scopedEndpointTarget(name, scopeID).ID
}

// scopedEndpointTarget preserves the facts required to interpret a virtual native key.
func scopedEndpointTarget(name, scopeID string) *basetypes.ToNode {
	target := &basetypes.ToNode{
		NodeKind: basetypes.KindFunction, Name: name, ScopeID: scopeID,
		IsResolved: false,
	}
	target.ID = target.NativeNodeID()
	return target
}

// assertScopedEndpointError compares the complete message and both error classes.
func assertScopedEndpointError(t testing.TB, label string, got, want error) {
	t.Helper()
	if (got == nil) != (want == nil) || fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("%s error = %v, frozen error = %v", label, got, want)
	}
	for _, sentinel := range []error{ErrProjectionEdgePersistence, ErrPersistedEdgeEndpoint} {
		if errors.Is(got, sentinel) != errors.Is(want, sentinel) {
			t.Fatalf("%s classification for %v differs: got %v, frozen %v", label, sentinel, got, want)
		}
	}
}

// assertScopedEndpointParity exercises both public validators against frozen code.
func assertScopedEndpointParity(t testing.TB, nodes map[string]*basetypes.Node, edges []*basetypes.Edge) {
	t.Helper()
	assertScopedEndpointError(t, "persisted", ValidateScopedPersistedEdges(edges), frozenScopedPersistedEdges(edges))
	assertScopedEndpointError(t, "endpoints", ValidateScopedEdgeEndpoints(nodes, edges), frozenScopedEdgeEndpoints(nodes, edges))
}

// TestScopedEndpointValidationEquivalence covers ordering, identities, and nil facts.
func TestScopedEndpointValidationEquivalence(t *testing.T) {
	caller := scopedEndpointNode("Caller", "scope-a", 1)
	target := scopedEndpointNode("Target", "scope-a", 2)
	sameScopeName := scopedEndpointNode("Target", "scope-a", 3)
	otherScopeName := scopedEndpointNode("Target", "scope-b", 2)
	orphan := scopedEndpointNode("Orphan", "scope-a", 4)
	unresolved := scopedEndpointTarget("External", "scope-a")
	unscoped := scopedEndpointTarget("External", "")
	all := map[string]*basetypes.Node{caller.ID: caller, target.ID: target, sameScopeName.ID: sameScopeName, otherScopeName.ID: otherScopeName}
	valid := &basetypes.Edge{From: caller.ID, To: target.ID, Kind: basetypes.EdgeCalls}
	missing := &basetypes.Edge{From: caller.ID, To: orphan.ID, Kind: basetypes.EdgeCalls}
	malformed := &basetypes.Edge{From: "NODE::malformed", To: target.ID, Kind: basetypes.EdgeCalls}
	projection := &basetypes.Edge{From: caller.ID, To: target.ID, Kind: basetypes.EdgeCalls, Meta: map[string]any{basetypes.MetaQueryCandidateBranch: true}}
	cases := []struct {
		name  string
		nodes map[string]*basetypes.Node
		edges []*basetypes.Edge
	}{
		{name: "nil inputs"},
		{name: "empty inputs", nodes: all, edges: []*basetypes.Edge{}},
		{name: "nil edge", nodes: all, edges: []*basetypes.Edge{nil}},
		{name: "resolved", nodes: all, edges: []*basetypes.Edge{valid}},
		{name: "same name same scope different identity", nodes: all, edges: []*basetypes.Edge{{From: target.ID, To: sameScopeName.ID, Kind: basetypes.EdgeCalls}}},
		{name: "same name different scope", nodes: all, edges: []*basetypes.Edge{{From: target.ID, To: otherScopeName.ID, Kind: basetypes.EdgeCalls}}},
		{name: "unresolved target", nodes: all, edges: []*basetypes.Edge{{From: caller.ID, To: unresolved.ID, UnresolvedTarget: unresolved, Kind: basetypes.EdgeCalls}}},
		{name: "unscoped unresolved target", nodes: all, edges: []*basetypes.Edge{{From: caller.ID, To: unscoped.ID, UnresolvedTarget: unscoped, Kind: basetypes.EdgeCalls}}},
		{name: "unresolved source", nodes: all, edges: []*basetypes.Edge{{From: unresolved.ID, UnresolvedSource: unresolved, To: target.ID, Kind: basetypes.EdgeCalls}}},
		{name: "empty source before target", nodes: all, edges: []*basetypes.Edge{{To: "broken", Kind: basetypes.EdgeCalls}}},
		{name: "empty target", nodes: all, edges: []*basetypes.Edge{{From: caller.ID, Kind: basetypes.EdgeCalls}}},
		{name: "opaque target", nodes: all, edges: []*basetypes.Edge{{From: caller.ID, To: "opaque", Kind: basetypes.EdgeCalls}}},
		{name: "malformed canonical target", nodes: all, edges: []*basetypes.Edge{{From: caller.ID, To: "UNRS::malformed", Kind: basetypes.EdgeCalls}}},
		{name: "missing source", edges: []*basetypes.Edge{valid}},
		{name: "nil source record", nodes: map[string]*basetypes.Node{caller.ID: nil, target.ID: target}, edges: []*basetypes.Edge{valid}},
		{name: "missing target zero candidates", nodes: all, edges: []*basetypes.Edge{missing}},
		{name: "nil target record", nodes: map[string]*basetypes.Node{caller.ID: caller, target.ID: nil}, edges: []*basetypes.Edge{valid}},
		{name: "missing target one candidate", nodes: map[string]*basetypes.Node{caller.ID: caller, target.ID: target}, edges: []*basetypes.Edge{{From: caller.ID, To: otherScopeName.ID, Kind: basetypes.EdgeCalls}}},
		{name: "projection precedes earlier malformed", nodes: all, edges: []*basetypes.Edge{malformed, projection}},
		{name: "projection precedes earlier missing", nodes: all, edges: []*basetypes.Edge{missing, projection}},
		{name: "later canonical error precedes missing", nodes: all, edges: []*basetypes.Edge{missing, malformed}},
		{name: "earlier canonical target before later source", nodes: all, edges: []*basetypes.Edge{{From: caller.ID, To: "bad-first-target", Kind: basetypes.EdgeCalls}, malformed}},
		{name: "source missing before target missing", edges: []*basetypes.Edge{missing, valid}},
		{name: "repeated resolved", nodes: all, edges: []*basetypes.Edge{valid, nil, valid, valid}},
		{name: "repeated unresolved", nodes: all, edges: []*basetypes.Edge{{From: caller.ID, To: unresolved.ID, UnresolvedTarget: unresolved, Kind: basetypes.EdgeCalls}, {From: target.ID, To: unresolved.ID, UnresolvedTarget: unresolved, Kind: basetypes.EdgeCalls}}},
		{name: "repeated malformed", nodes: all, edges: []*basetypes.Edge{malformed, malformed}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) { assertScopedEndpointParity(t, test.nodes, test.edges) })
	}
}

// TestScopedEndpointValidationCallIsolation rejects cached state from earlier calls.
func TestScopedEndpointValidationCallIsolation(t *testing.T) {
	caller := scopedEndpointNode("Caller", "scope-a", 1)
	target := scopedEndpointNode("Target", "scope-a", 2)
	edge := &basetypes.Edge{From: caller.ID, To: target.ID, Kind: basetypes.EdgeCalls}
	nodes := map[string]*basetypes.Node{caller.ID: caller, target.ID: target}
	assertScopedEndpointParity(t, nodes, []*basetypes.Edge{edge})
	delete(nodes, target.ID)
	assertScopedEndpointParity(t, nodes, []*basetypes.Edge{edge})
	nodes[target.ID] = target
	edge.To = scopedEndpointUnresolved("External", "scope-b")
	edge.UnresolvedTarget = scopedEndpointTarget("External", "scope-b")
	assertScopedEndpointParity(t, nodes, []*basetypes.Edge{edge})
	edge.From = edge.To
	edge.UnresolvedSource = edge.UnresolvedTarget
	assertScopedEndpointParity(t, nodes, []*basetypes.Edge{edge})
	edge.From, edge.To = caller.ID, target.ID
	edge.UnresolvedSource, edge.UnresolvedTarget = nil, nil
	assertScopedEndpointParity(t, nodes, []*basetypes.Edge{edge})
}

// scopedEndpointMixedCase builds bounded cases with at most one candidate per ID.
func scopedEndpointMixedCase(data []byte) (map[string]*basetypes.Node, []*basetypes.Edge) {
	pool := make([]string, 0, 20)
	virtual := make(map[string]*basetypes.ToNode)
	nodes := make(map[string]*basetypes.Node, 8)
	for index := 0; index < 8; index++ {
		node := scopedEndpointNode("Function"+strconv.Itoa(index), "scope-"+strconv.Itoa(index%2), index+1)
		pool = append(pool, node.ID)
		if len(data) == 0 || data[index%len(data)]&1 == 0 {
			nodes[node.ID] = node
		}
	}
	for index := 0; index < 4; index++ {
		target := scopedEndpointTarget("External"+strconv.Itoa(index), "scope-a")
		pool = append(pool, target.ID)
		virtual[target.ID] = target
	}
	pool = append(pool, "", "opaque", "NODE::", "UNRS::", "NODE::malformed", "UNRS::malformed")
	count := len(data) / 3
	if count > scopedEndpointFuzzEdges {
		count = scopedEndpointFuzzEdges
	}
	edges := make([]*basetypes.Edge, 0, count)
	for index := 0; index < count; index++ {
		part := data[index*3 : index*3+3]
		edge := scopedEndpointMixedEdge(part, pool)
		if edge != nil {
			edge.UnresolvedSource, edge.UnresolvedTarget = virtual[edge.From], virtual[edge.To]
		}
		edges = append(edges, edge)
	}
	return nodes, edges
}

// scopedEndpointMixedEdge combines canonical, invalid, nil, and projected facts.
func scopedEndpointMixedEdge(data []byte, pool []string) *basetypes.Edge {
	if data[2]%11 == 0 {
		return nil
	}
	edge := &basetypes.Edge{From: pool[int(data[0])%len(pool)], To: pool[int(data[1])%len(pool)], Kind: basetypes.EdgeCalls}
	if data[2]%7 == 0 {
		edge.Meta = map[string]any{basetypes.MetaQueryCandidateBranch: true}
	}
	return edge
}

// TestScopedEndpointValidationRandomEquivalence uses a stable seed and bounded facts.
func TestScopedEndpointValidationRandomEquivalence(t *testing.T) {
	random := rand.New(rand.NewSource(scopedEndpointRandomSeed))
	for index := 0; index < scopedEndpointRandomRuns; index++ {
		data := make([]byte, 3*(1+random.Intn(scopedEndpointFuzzEdges)))
		if _, err := random.Read(data); err != nil {
			t.Fatal(err)
		}
		data = scopedEndpointRandomMode(data, index%4)
		nodes, edges := scopedEndpointMixedCase(data)
		assertScopedEndpointParity(t, nodes, edges)
	}
}

// scopedEndpointRandomMode keeps projection errors from hiding all later checks.
func scopedEndpointRandomMode(data []byte, mode int) []byte {
	if mode == 0 {
		return data
	}
	for index := 0; index+2 < len(data); index += 3 {
		data[index+2] = 1
		if mode >= 2 {
			data[index] %= 8
			data[index+1] %= 8
		}
		if mode == 3 {
			data[index+1] = 8 + data[index+1]%4
		}
	}
	return data
}

// FuzzScopedEndpointValidationEquivalence compares both validators on bounded input.
func FuzzScopedEndpointValidationEquivalence(f *testing.F) {
	for _, seed := range [][]byte{{}, {0, 2, 1}, {0, 8, 1, 0, 8, 1}, {0, 12, 1, 1, 2, 7}, {1, 2, 1, 13, 3, 1}} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > scopedEndpointFuzzLimit {
			data = data[:scopedEndpointFuzzLimit]
		}
		nodes, edges := scopedEndpointMixedCase(data)
		assertScopedEndpointParity(t, nodes, edges)
	})
}

// scopedEndpointBenchmarkCase owns stable inputs shared by baseline and candidate.
type scopedEndpointBenchmarkCase struct {
	name  string
	nodes map[string]*basetypes.Node
	edges []*basetypes.Edge
}

// scopedEndpointBenchmarkFixture builds entirely valid canonical benchmark facts.
func scopedEndpointBenchmarkFixture(name string, edgeCount, identityCount int, unresolved bool) scopedEndpointBenchmarkCase {
	nodes := make(map[string]*basetypes.Node, identityCount)
	ids := make([]string, 0, identityCount)
	for index := 0; index < identityCount; index++ {
		node := scopedEndpointNode("Function"+strconv.Itoa(index), "scope-benchmark", index+1)
		nodes[node.ID] = node
		ids = append(ids, node.ID)
	}
	edges := make([]*basetypes.Edge, edgeCount)
	for index := range edges {
		from, to := ids[(index*2)%identityCount], ids[(index*2+1)%identityCount]
		if unresolved {
			from = ids[index%identityCount]
			to = scopedEndpointUnresolved("External"+strconv.Itoa(index%identityCount), "scope-benchmark")
		}
		edges[index] = &basetypes.Edge{From: from, To: to, Kind: basetypes.EdgeCalls}
		if unresolved {
			edges[index].UnresolvedTarget = scopedEndpointTarget("External"+strconv.Itoa(index%identityCount), "scope-benchmark")
		}
	}
	return scopedEndpointBenchmarkCase{name: name, nodes: nodes, edges: edges}
}

// scopedEndpointBenchmarkCases exposes small, unique, and repeated endpoint costs.
func scopedEndpointBenchmarkCases() []scopedEndpointBenchmarkCase {
	return []scopedEndpointBenchmarkCase{
		scopedEndpointBenchmarkFixture("single_resolved", 1, 2, false),
		scopedEndpointBenchmarkFixture("single_unresolved", 1, 2, true),
		scopedEndpointBenchmarkFixture("unique_resolved", 512, 1024, false),
		scopedEndpointBenchmarkFixture("unique_unresolved", 512, 1024, true),
		scopedEndpointBenchmarkFixture("repeated_resolved", 512, 16, false),
		scopedEndpointBenchmarkFixture("repeated_unresolved", 512, 8, true),
	}
}

// BenchmarkScopedPersistedEdges compares complete persisted-edge validation costs.
func BenchmarkScopedPersistedEdges(b *testing.B) {
	for _, fixture := range scopedEndpointBenchmarkCases() {
		b.Run(fixture.name, func(b *testing.B) { benchmarkScopedPersistedCase(b, fixture) })
	}
}

// benchmarkScopedPersistedCase uses identical facts for both validation versions.
func benchmarkScopedPersistedCase(b *testing.B, fixture scopedEndpointBenchmarkCase) {
	validators := []struct {
		name     string
		validate func([]*basetypes.Edge) error
	}{
		{name: "baseline", validate: frozenScopedPersistedEdges},
		{name: "candidate", validate: ValidateScopedPersistedEdges},
	}
	for _, validator := range validators {
		b.Run(validator.name, func(b *testing.B) {
			b.ReportAllocs()
			for iteration := 0; iteration < b.N; iteration++ {
				if err := validator.validate(fixture.edges); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkScopedEdgeEndpoints compares full canonical and existence validation.
func BenchmarkScopedEdgeEndpoints(b *testing.B) {
	for _, fixture := range scopedEndpointBenchmarkCases() {
		b.Run(fixture.name, func(b *testing.B) { benchmarkScopedEndpointCase(b, fixture) })
	}
}

// benchmarkScopedEndpointCase keeps node lookups and candidate setup out of timing.
func benchmarkScopedEndpointCase(b *testing.B, fixture scopedEndpointBenchmarkCase) {
	validators := []struct {
		name     string
		validate func(map[string]*basetypes.Node, []*basetypes.Edge) error
	}{
		{name: "baseline", validate: frozenScopedEdgeEndpoints},
		{name: "candidate", validate: ValidateScopedEdgeEndpoints},
	}
	for _, validator := range validators {
		b.Run(validator.name, func(b *testing.B) {
			b.ReportAllocs()
			for iteration := 0; iteration < b.N; iteration++ {
				if err := validator.validate(fixture.nodes, fixture.edges); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
