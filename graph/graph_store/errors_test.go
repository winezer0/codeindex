package graph_store

import (
	"errors"
	"testing"

	"github.com/winezer0/parser/basetypes"
)

func TestValidateNodeIdentity(t *testing.T) {
	canonical := func(scopeID string) string {
		return basetypes.ToNode{
			NodeKind:   basetypes.KindFunction,
			Name:       "Run",
			FilePath:   "main.go",
			StartLine:  1,
			StartCol:   1,
			ScopeID:    scopeID,
			IsResolved: true,
		}.ToNodeID()
	}

	tests := []struct {
		name    string
		node    *basetypes.Node
		wantErr bool
	}{
		{name: "matching scope", node: &basetypes.Node{ID: canonical("scope-a"), ScopeID: "scope-a"}},
		{name: "mismatched scope", node: &basetypes.Node{ID: canonical("scope-a"), ScopeID: "scope-b"}, wantErr: true},
		{name: "malformed canonical ID", node: &basetypes.Node{ID: "NODE::legacy", ScopeID: "scope-a"}, wantErr: true},
		{name: "unscoped node", node: &basetypes.Node{ID: canonical("scope-a")}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := ValidateNodeIdentity(test.node)
			if test.wantErr {
				if !errors.Is(err, ErrNodeIdentityScope) && !errors.Is(err, ErrNodeIdentityInvalid) {
					t.Fatalf("error = %v, want node identity validation error", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestValidatePersistedNode(t *testing.T) {
	scopeID := "scope-a"
	node := &basetypes.Node{
		Kind: basetypes.KindFunction, Name: "Run", FilePath: "main.go",
		StartLine: 1, StartCol: 1, ScopeID: scopeID,
	}
	node.ID = basetypes.ToNode{
		NodeKind: node.Kind, Name: node.Name, FilePath: node.FilePath,
		StartLine: node.StartLine, StartCol: node.StartCol, ScopeID: scopeID,
		IsResolved: true,
	}.ToNodeID()

	tests := []struct {
		name    string
		mutate  func(*basetypes.Node)
		wantErr error
	}{
		{name: "canonical node", mutate: func(*basetypes.Node) {}},
		{name: "opaque scoped ID", mutate: func(n *basetypes.Node) { n.ID = "opaque-node" }, wantErr: ErrPersistedNodeOpaque},
		{name: "unresolved ID", mutate: func(n *basetypes.Node) {
			n.ID = basetypes.ToNode{NodeKind: n.Kind, Name: n.Name, FilePath: n.FilePath, StartLine: n.StartLine, StartCol: n.StartCol, ScopeID: n.ScopeID}.ToNodeID()
		}, wantErr: ErrPersistedNodeUnresolved},
		{name: "field mismatch", mutate: func(n *basetypes.Node) { n.Name = "Changed" }, wantErr: ErrPersistedNodeFields},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			candidate := *node
			test.mutate(&candidate)
			err := ValidatePersistedNode(&candidate)
			if test.wantErr == nil {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if !errors.Is(err, test.wantErr) {
				t.Fatalf("error = %v, want %v", err, test.wantErr)
			}
		})
	}
}

func TestValidatePersistedNodeRejectsToNodeOnlyAndIncompleteIdentity(t *testing.T) {
	scopeID := "scope-a"
	tests := []struct {
		name string
		id   basetypes.ToNode
		node basetypes.Node
	}{
		{
			name: "method-only name extension",
			id: basetypes.ToNode{
				NodeKind: basetypes.KindMethod, Method: "Run", FilePath: "main.go",
				StartLine: 4, StartCol: 1, PkgName: "pkg", TypeName: "Worker",
				ScopeID: scopeID, IsResolved: true,
			},
			node: basetypes.Node{
				Kind: basetypes.KindMethod, Name: "Run", QualName: "pkg.Worker.Run",
				FilePath: "main.go", StartLine: 4, PkgName: "pkg", TypeName: "Worker",
				Language: basetypes.LanguageGo, ScopeID: scopeID,
			},
		},
		{
			name: "legacy omitted optional fields",
			id: basetypes.ToNode{
				NodeKind: basetypes.KindFunction, Name: "Run", FilePath: "main.go",
				StartLine: 8, StartCol: 1, ScopeID: scopeID, IsResolved: true,
			},
			node: basetypes.Node{
				Kind: basetypes.KindFunction, Name: "Run", QualName: "pkg.Run",
				FilePath: "main.go", StartLine: 8, PkgName: "pkg",
				Language: basetypes.LanguageGo, ScopeID: scopeID,
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			node := test.node
			node.ID = test.id.ToNodeID()
			if err := ValidatePersistedNode(&node); !errors.Is(err, ErrPersistedNodeFields) {
				t.Fatalf("error = %v, want %v", err, ErrPersistedNodeFields)
			}
		})
	}
}

func TestValidatePersistedNodeRejectsColumnCompatibility(t *testing.T) {
	node := &basetypes.Node{Kind: basetypes.KindFunction, Name: "Run", FilePath: "main.go", StartLine: 1, StartCol: 0, ScopeID: "scope-a"}
	node.ID = basetypes.ToNode{NodeKind: node.Kind, Name: node.Name, FilePath: node.FilePath, StartLine: node.StartLine, StartCol: 1, ScopeID: node.ScopeID, IsResolved: true}.ToNodeID()
	if err := ValidatePersistedNode(node); !errors.Is(err, ErrPersistedNodeFields) {
		t.Fatalf("error = %v, want %v", err, ErrPersistedNodeFields)
	}
}

func TestValidatePersistedNodeRejectsEncodedOptionalFieldConflict(t *testing.T) {
	scopeID := "scope-a"
	node := &basetypes.Node{
		Kind: basetypes.KindFunction, Name: "Run", QualName: "pkg.Other",
		FilePath: "main.go", StartLine: 1, StartCol: 1, PkgName: "pkg", ScopeID: scopeID,
	}
	node.ID = basetypes.ToNode{
		NodeKind: node.Kind, Name: node.Name, QualName: "pkg.Run", FilePath: node.FilePath,
		StartLine: node.StartLine, StartCol: node.StartCol, PkgName: node.PkgName,
		ScopeID: scopeID, IsResolved: true,
	}.ToNodeID()
	if err := ValidatePersistedNode(node); !errors.Is(err, ErrPersistedNodeFields) {
		t.Fatalf("error = %v, want %v", err, ErrPersistedNodeFields)
	}
}

func TestValidateScopedPersistedEdgesRejectsEveryUnresolvedSource(t *testing.T) {
	unresolved := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Run", IsResolved: false}.ToNodeID()
	resolved := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Caller", IsResolved: true}.ToNodeID()
	for _, kind := range []basetypes.EdgeKind{basetypes.EdgeArgOf, basetypes.EdgeReturnsTo, basetypes.EdgeValueFlow} {
		if err := ValidateScopedPersistedEdges([]*basetypes.Edge{{From: unresolved, To: resolved, Kind: kind}}); !errors.Is(err, ErrPersistedEdgeEndpoint) {
			t.Fatalf("kind %s error = %v, want %v", kind, err, ErrPersistedEdgeEndpoint)
		}
	}
	if err := ValidateScopedPersistedEdges([]*basetypes.Edge{{From: unresolved, To: resolved, Kind: basetypes.EdgeCalls}}); !errors.Is(err, ErrPersistedEdgeEndpoint) {
		t.Fatalf("calls edge error = %v, want %v", err, ErrPersistedEdgeEndpoint)
	}
}

func TestValidateScopedEdgeEndpointsAllowsUnresolvedModuleWithoutScope(t *testing.T) {
	scopeID := "scope-a"
	from := &basetypes.Node{Kind: basetypes.KindImport, Name: "yaml", FilePath: "main.go", ScopeID: scopeID}
	from.ID = basetypes.ToNode{
		NodeKind: from.Kind, Name: from.Name, FilePath: from.FilePath,
		ScopeID: scopeID, IsResolved: true,
	}.ToNodeID()
	to := basetypes.ToNode{
		NodeKind: basetypes.KindModule, Name: "yaml.v3", PkgName: "gopkg.in/yaml.v3",
		Language: "go", Version: "v3.0.1", IsResolved: false,
	}.ToNodeID()
	edge := &basetypes.Edge{From: from.ID, To: to, Kind: basetypes.EdgeDependsOnModule}

	if err := basetypes.ValidateEdgeSemanticContract(edge); err != nil {
		t.Fatalf("semantic contract error = %v", err)
	}
	if err := ValidateScopedEdgeEndpoints(map[string]*basetypes.Node{from.ID: from}, []*basetypes.Edge{edge}); err != nil {
		t.Fatalf("unscoped unresolved module target error = %v", err)
	}
}

func TestValidateScopedEdgeEndpointsAllowsScopedUnresolvedModule(t *testing.T) {
	scopeID := "scope-a"
	from := &basetypes.Node{Kind: basetypes.KindImport, Name: "yaml", FilePath: "main.go", ScopeID: scopeID}
	from.ID = basetypes.ToNode{
		NodeKind: from.Kind, Name: from.Name, FilePath: from.FilePath,
		ScopeID: scopeID, IsResolved: true,
	}.ToNodeID()
	to := basetypes.ToNode{
		NodeKind: basetypes.KindModule, Name: "yaml.v3", PkgName: "gopkg.in/yaml.v3",
		Language: "go", Version: "v3.0.1", ScopeID: scopeID, IsResolved: false,
	}.ToNodeID()
	edge := &basetypes.Edge{From: from.ID, To: to, Kind: basetypes.EdgeDependsOnModule}

	if err := basetypes.ValidateEdgeSemanticContract(edge); err != nil {
		t.Fatalf("semantic contract error = %v", err)
	}
	if err := ValidateScopedEdgeEndpoints(map[string]*basetypes.Node{from.ID: from}, []*basetypes.Edge{edge}); err != nil {
		t.Fatalf("scoped unresolved module target should be accepted: %v", err)
	}
}

func TestValidateFinalGraphSnapshotRejectsOrphanEndpoint(t *testing.T) {
	node := &basetypes.Node{Kind: basetypes.KindFunction, Name: "Caller", FilePath: "main.go", StartLine: 1, ScopeID: "scope-a"}
	node.ID = basetypes.ToNode{NodeKind: node.Kind, Name: node.Name, FilePath: node.FilePath, StartLine: node.StartLine, ScopeID: node.ScopeID, IsResolved: true}.ToNodeID()
	orphan := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Missing", FilePath: "missing.go", StartLine: 1, ScopeID: "scope-a", IsResolved: true}.ToNodeID()
	err := ValidateFinalGraphSnapshot([]*basetypes.Node{node}, []*basetypes.Edge{{From: node.ID, To: orphan, Kind: basetypes.EdgeCalls}})
	if !errors.Is(err, ErrPersistedEdgeEndpoint) {
		t.Fatalf("error = %v, want %v", err, ErrPersistedEdgeEndpoint)
	}
}

func TestValidatePersistedEdgesRejectsQueryCandidateBranch(t *testing.T) {
	err := ValidatePersistedEdges([]*basetypes.Edge{{
		From: "caller", To: "target", Kind: basetypes.EdgeCalls,
		Meta: map[string]any{basetypes.MetaQueryCandidateBranch: true},
	}})
	if !errors.Is(err, ErrProjectionEdgePersistence) {
		t.Fatalf("error = %v, want %v", err, ErrProjectionEdgePersistence)
	}
}
