package graph_memory

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// validateMemoryNodesLegacy freezes the previous two-pass algorithm for differential checks and benchmarks.
func validateMemoryNodesLegacy(g *Graph, nodes []*basetypes.Node) error {
	for i, node := range nodes {
		if node != nil {
			if err := graph_store.NormalizePersistedAccessScopes(node); err != nil {
				return fmt.Errorf("node %d: access boundaries: %w", i, err)
			}
			if err := graph_store.ValidatePersistedNode(node); err != nil && node.ScopeID != "" {
				return fmt.Errorf("node %d: %w", i, err)
			}
		}
		if err := graph_store.ValidateExternalNodeQualName(node); err != nil {
			return fmt.Errorf("node %d: %w", i, err)
		}
	}
	active := g.scopedMode()
	if !active {
		for _, node := range nodes {
			if node != nil && node.ScopeID != "" {
				active = true
				break
			}
		}
	}
	if !active {
		return nil
	}
	for i, node := range nodes {
		if node != nil && node.ScopeID == "" {
			return fmt.Errorf("node %d: scope ID is required once scoped graph writes begin", i)
		}
		if err := graph_store.ValidatePersistedNode(node); err != nil {
			return fmt.Errorf("node %d: %w", i, err)
		}
	}
	return nil
}

// validationNode creates a canonical scoped node using the existing graph fixture identity rules.
func validationNode(scopeID string) *basetypes.Node {
	return canonicalMemoryTestNode(stampMemoryTestNode(&basetypes.Node{
		Kind: basetypes.KindFunction, Name: "Run", FilePath: "pkg/run.go", StartLine: 1, ScopeID: scopeID,
	}, "node-validation"))
}

// TestMemoryNodeValidationParity preserves classifications, error order and normalized boundary facts.
func TestMemoryNodeValidationParity(t *testing.T) {
	for _, active := range []bool{false, true} {
		t.Run(fmt.Sprint(active), func(t *testing.T) {
			registered := New()
			scopeID := registerMemoryTestScope(t, registered, "node-validation")
			g := New()
			if active {
				g = registered
			}
			for _, test := range []struct {
				name       string
				makeNodes  func() []*basetypes.Node
				wantError  error
				wantPrefix string
			}{
				{name: "empty"},
				{name: "nil", makeNodes: func() []*basetypes.Node { return []*basetypes.Node{nil} }},
				{name: "valid", makeNodes: func() []*basetypes.Node { return []*basetypes.Node{validationNode(scopeID)} }},
				{name: "shared pointer", makeNodes: func() []*basetypes.Node {
					n := validationNode(scopeID)
					return []*basetypes.Node{n, nil, n}
				}},
				{name: "opaque", makeNodes: func() []*basetypes.Node {
					n := validationNode(scopeID)
					n.ID = "opaque"
					return []*basetypes.Node{n}
				}, wantError: graph_store.ErrPersistedNodeOpaque, wantPrefix: "node 0:"},
				{name: "empty ID", makeNodes: func() []*basetypes.Node {
					n := validationNode(scopeID)
					n.ID = ""
					return []*basetypes.Node{n}
				}, wantError: graph_store.ErrNodeIdentityInvalid, wantPrefix: "node 0:"},
				{name: "malformed ID", makeNodes: func() []*basetypes.Node {
					n := validationNode(scopeID)
					n.ID = basetypes.ResolvedNodePrefix + "broken"
					return []*basetypes.Node{n}
				}, wantError: graph_store.ErrNodeIdentityInvalid, wantPrefix: "node 0:"},
				{name: "unresolved", makeNodes: func() []*basetypes.Node {
					n := validationNode(scopeID)
					target := basetypes.ToNodeFromID(n.ID)
					target.ID, target.IsResolved = "", false
					n.ID = target.InitToNodeID()
					return []*basetypes.Node{n}
				}, wantError: graph_store.ErrPersistedNodeUnresolved, wantPrefix: "node 0:"},
				{name: "external qualified name", makeNodes: func() []*basetypes.Node {
					n := validationNode(scopeID)
					n.DeclarationOrigin, n.ResolutionState, n.PkgName = basetypes.DeclarationSynthetic, basetypes.ResolutionExternal, "external/pkg"
					return []*basetypes.Node{n}
				}, wantError: graph_store.ErrPersistedExternalQualName, wantPrefix: "node 0:"},
				{name: "scope mismatch", makeNodes: func() []*basetypes.Node {
					n := validationNode(scopeID)
					n.ID = n.IdentityTarget().InitToNodeID()
					n.ScopeID = "other"
					return []*basetypes.Node{n}
				}, wantError: graph_store.ErrNodeIdentityScope, wantPrefix: "node 0:"},
				{name: "field mismatch", makeNodes: func() []*basetypes.Node {
					n := validationNode(scopeID)
					n.Name = "Changed"
					return []*basetypes.Node{n}
				}, wantError: graph_store.ErrPersistedNodeFields, wantPrefix: "node 0:"},
				{name: "parsed boundary", makeNodes: func() []*basetypes.Node {
					n := validationNode(scopeID)
					n.AccessScopeState = basetypes.AccessScopeStateParsed
					return []*basetypes.Node{n}
				}, wantError: graph_store.ErrPersistedAccessScope, wantPrefix: "node 0: access boundaries:"},
				{name: "normalized boundaries", makeNodes: func() []*basetypes.Node {
					n := validationNode(scopeID)
					n.AccessScopeState = basetypes.AccessScopeStateComplete
					n.AccessScopes = []basetypes.AccessScopeFact{
						{Scope: basetypes.AccessScopeAssembly, Identity: " assembly ", Origin: basetypes.AccessScopeOriginDeclaration},
						{Scope: basetypes.AccessScopeAssembly, Identity: "assembly", Origin: basetypes.AccessScopeOriginDeclaration},
					}
					return []*basetypes.Node{n}
				}},
				{name: "mixed batch error priority", makeNodes: func() []*basetypes.Node {
					n := validationNode(scopeID)
					n.Name = "Changed"
					return []*basetypes.Node{{ID: "unscoped", Kind: basetypes.KindFunction}, n}
				}, wantError: graph_store.ErrPersistedNodeFields, wantPrefix: "node 1:"},
			} {
				t.Run(test.name, func(t *testing.T) {
					var current, previous []*basetypes.Node
					if test.makeNodes != nil {
						current, previous = test.makeNodes(), test.makeNodes()
					}
					got, want := g.validateNodesForWrite(current), validateMemoryNodesLegacy(g, previous)
					require.Equal(t, fmt.Sprint(want), fmt.Sprint(got))
					if test.wantError != nil {
						require.ErrorIs(t, got, test.wantError)
						require.Contains(t, got.Error(), test.wantPrefix)
					} else {
						require.NoError(t, got)
					}
					require.Equal(t, previous, current)
				})
			}
			for _, mixed := range []bool{false, true} {
				nodes := []*basetypes.Node{{ID: "opaque", Kind: basetypes.KindFunction}}
				if mixed {
					nodes = append(nodes, validationNode(scopeID))
				}
				err := g.validateNodesForWrite(nodes)
				if active || mixed {
					require.EqualError(t, err, "node 0: scope ID is required once scoped graph writes begin")
				} else {
					require.NoError(t, err)
				}
			}
		})
	}
}

// TestReadSnapshotStillRejectsInvalidNodes keeps full node validation at the read-snapshot boundary.
func TestReadSnapshotStillRejectsInvalidNodes(t *testing.T) {
	g := New()
	scopeID := registerMemoryTestScope(t, g, "node-validation")
	node := validationNode(scopeID)
	require.NoError(t, g.AddNodeContext(t.Context(), node))
	g.shardFor(node.ID).nodes[node.ID].Name = "corrupted"
	_, err := g.cloneIndexedReadSnapshot(t.Context())
	require.ErrorIs(t, err, graph_store.ErrPersistedNodeFields)
}

// BenchmarkMemoryNodeValidation compares one complete validation with the frozen two-pass control.
func BenchmarkMemoryNodeValidation(b *testing.B) {
	g := New()
	for _, restricted := range []bool{false, true} {
		nodes := make([]*basetypes.Node, 1000)
		for i := range nodes {
			n := validationNode("benchmark-scope")
			n.Name = fmt.Sprintf("Run%d", i)
			if restricted {
				n.AccessScopeState = basetypes.AccessScopeStateComplete
				n.AccessScopes = []basetypes.AccessScopeFact{{Scope: basetypes.AccessScopeAssembly, Identity: "assembly", Origin: basetypes.AccessScopeOriginDeclaration}}
			}
			nodes[i] = canonicalMemoryTestNode(n)
		}
		for _, test := range []struct {
			name  string
			check func(*Graph, []*basetypes.Node) error
		}{
			{name: "two-pass", check: validateMemoryNodesLegacy},
			{name: "one-pass", check: (*Graph).validateNodesForWrite},
		} {
			b.Run(fmt.Sprintf("restricted=%t/%s", restricted, test.name), func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					if err := test.check(g, nodes); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
