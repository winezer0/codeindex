package graph_store

import (
	"errors"
	"testing"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/callable"
	"github.com/winezer0/parser/modelutils/edgevalidation"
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
		{name: "matching scope", node: &basetypes.Node{ID: canonical("scope-a"), Kind: basetypes.KindFunction, Name: "Run", FilePath: "main.go", StartLine: 1, StartCol: 1, ScopeID: "scope-a"}},
		{name: "mismatched scope", node: &basetypes.Node{ID: canonical("scope-a"), Kind: basetypes.KindFunction, Name: "Run", FilePath: "main.go", StartLine: 1, StartCol: 1, ScopeID: "scope-b"}, wantErr: true},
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
		}, wantErr: ErrPersistedNodeFields},
		{name: "field mismatch", mutate: func(n *basetypes.Node) { n.Name = "Changed" }, wantErr: ErrPersistedNodeFields},
		{name: "system layer mismatch", mutate: func(n *basetypes.Node) { n.SystemLayer = basetypes.SystemLayerStdlib }, wantErr: ErrPersistedNodeFields},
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

func TestValidatePersistedNodeRejectsCanonicalUnscopedNode(t *testing.T) {
	node := &basetypes.Node{Kind: basetypes.KindFunction, Name: "Run", FilePath: "main.go", StartLine: 1}
	node.ID = basetypes.ToNode{NodeKind: node.Kind, Name: node.Name, FilePath: node.FilePath, StartLine: node.StartLine, IsResolved: true}.ToNodeID()
	if err := ValidatePersistedNode(node); !errors.Is(err, ErrPersistedNodeFields) {
		t.Fatalf("error = %v, want %v", err, ErrPersistedNodeFields)
	}
}

func TestValidatePersistedNodeClassifiesAccessScopeErrors(t *testing.T) {
	node := &basetypes.Node{Kind: basetypes.KindFunction, Name: "Run", FilePath: "main.go", StartLine: 1, StartCol: 1, ScopeID: "scope-a"}
	node.ID = basetypes.ToNode{NodeKind: node.Kind, Name: node.Name, FilePath: node.FilePath, StartLine: node.StartLine, StartCol: node.StartCol, ScopeID: node.ScopeID, IsResolved: true}.ToNodeID()
	node.AccessScopeState = basetypes.AccessScopeStateComplete
	node.AccessScopes = []basetypes.AccessScopeFact{{Scope: basetypes.AccessScopeAssembly, Origin: basetypes.AccessScopeOriginDeclaration}}
	err := ValidatePersistedNode(node)
	if !errors.Is(err, ErrPersistedAccessScope) || !errors.Is(err, callable.ErrAccessScopeIdentityIncomplete) {
		t.Fatalf("error = %v", err)
	}
}

func TestNormalizePersistedAccessScopesRejectsParsedAndAllowsIncomplete(t *testing.T) {
	tests := []struct {
		name    string
		node    *basetypes.Node
		wantErr bool
	}{
		{name: "parsed", node: &basetypes.Node{AccessScopeState: basetypes.AccessScopeStateParsed}, wantErr: true},
		{name: "incomplete", node: &basetypes.Node{AccessScopeState: basetypes.AccessScopeStateIncomplete, AccessScopes: []basetypes.AccessScopeFact{{Scope: basetypes.AccessScopeAssembly, Origin: basetypes.AccessScopeOriginDeclaration}}}},
		{name: "empty unrestricted", node: &basetypes.Node{}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := NormalizePersistedAccessScopes(test.node)
			if test.wantErr && !errors.Is(err, callable.ErrAccessScopeStateInvalid) {
				t.Fatalf("error = %v", err)
			}
			if !test.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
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
	unresolved := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Run", IsResolved: false}
	unresolved.ID = unresolved.ToNodeID()
	resolved := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Caller", IsResolved: true}.ToNodeID()
	for _, kind := range []basetypes.EdgeKind{basetypes.EdgeArgOf, basetypes.EdgeReturnsTo, basetypes.EdgeValueFlow} {
		if err := ValidateScopedPersistedEdges([]*basetypes.Edge{{From: unresolved.ID, UnresolvedSource: unresolved.Clone(), To: resolved, Kind: kind}}); !errors.Is(err, ErrPersistedEdgeEndpoint) {
			t.Fatalf("kind %s error = %v, want %v", kind, err, ErrPersistedEdgeEndpoint)
		}
	}
	if err := ValidateScopedPersistedEdges([]*basetypes.Edge{{From: unresolved.ID, UnresolvedSource: unresolved.Clone(), To: resolved, Kind: basetypes.EdgeCalls}}); !errors.Is(err, ErrPersistedEdgeEndpoint) {
		t.Fatalf("calls edge error = %v, want %v", err, ErrPersistedEdgeEndpoint)
	}
	native := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Run"}
	native.ID = native.NativeNodeID()
	edge := &basetypes.Edge{From: native.ID, UnresolvedSource: native.Clone(), To: resolved, Kind: basetypes.EdgeReturnsTo}
	if err := ValidateScopedPersistedEdges([]*basetypes.Edge{edge}); !errors.Is(err, ErrPersistedEdgeEndpoint) {
		t.Fatalf("native source error = %v, want %v", err, ErrPersistedEdgeEndpoint)
	}
}
func TestValidateScopedEdgeEndpointsAllowsUnresolvedModuleWithoutScope(t *testing.T) {
	scopeID := "scope-a"
	from := &basetypes.Node{Kind: basetypes.KindFile, Name: "main.go", FilePath: "main.go", ScopeID: scopeID}
	from.ID = basetypes.ToNode{
		NodeKind: from.Kind, Name: from.Name, FilePath: from.FilePath,
		ScopeID: scopeID, IsResolved: true,
	}.ToNodeID()
	to := basetypes.ToNode{
		NodeKind: basetypes.KindModule, Name: "yaml.v3", PkgName: "gopkg.in/yaml.v3",
		Language: "go", Version: "v3.0.1", IsResolved: false,
	}
	edge := &basetypes.Edge{From: from.ID, Kind: basetypes.EdgeDependsOnModule}
	edge.SetTarget(to)
	if err := edgevalidation.ValidateEndpointKinds(edge, from.Kind, to.NodeKind); err != nil {
		t.Fatalf("semantic contract error = %v", err)
	}
	if err := ValidateScopedEdgeEndpoints(map[string]*basetypes.Node{from.ID: from}, []*basetypes.Edge{edge}); err != nil {
		t.Fatalf("unscoped unresolved module target error = %v", err)
	}
}
func TestValidateScopedEdgeEndpointsAllowsScopedUnresolvedModule(t *testing.T) {
	scopeID := "scope-a"
	from := &basetypes.Node{Kind: basetypes.KindFile, Name: "main.go", FilePath: "main.go", ScopeID: scopeID}
	from.ID = basetypes.ToNode{
		NodeKind: from.Kind, Name: from.Name, FilePath: from.FilePath,
		ScopeID: scopeID, IsResolved: true,
	}.ToNodeID()
	to := basetypes.ToNode{
		NodeKind: basetypes.KindModule, Name: "yaml.v3", PkgName: "gopkg.in/yaml.v3",
		Language: "go", Version: "v3.0.1", ScopeID: scopeID, IsResolved: false,
	}
	edge := &basetypes.Edge{From: from.ID, Kind: basetypes.EdgeDependsOnModule}
	edge.SetTarget(to)
	if err := edgevalidation.ValidateEndpointKinds(edge, from.Kind, to.NodeKind); err != nil {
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

func TestValidateFinalGraphSnapshotRejectsBindingOwnershipViolations(t *testing.T) {
	makeNode := func(kind basetypes.NodeKind, name string, line int) *basetypes.Node {
		node := &basetypes.Node{Kind: kind, Name: name, FilePath: "main.go", StartLine: line, ScopeID: "scope-a"}
		node.ID = basetypes.ToNode{NodeKind: kind, Name: name, FilePath: node.FilePath, StartLine: line, ScopeID: node.ScopeID, IsResolved: true}.ToNodeID()
		return node
	}
	binding := makeNode(basetypes.KindParam, "value", 3)
	local := makeNode(basetypes.KindLocal, "temporary", 4)
	ownerA := makeNode(basetypes.KindFunction, "First", 1)
	ownerB := makeNode(basetypes.KindFunction, "Second", 10)
	nodes := []*basetypes.Node{binding, local, ownerA, ownerB}
	cases := []struct {
		name    string
		edges   []*basetypes.Edge
		wantErr error
	}{
		{name: "duplicate same owner accepted", edges: []*basetypes.Edge{{From: binding.ID, To: ownerA.ID, Kind: basetypes.EdgeParamOf}, {From: binding.ID, To: ownerA.ID, Kind: basetypes.EdgeParamOf}}},
		{name: "different owners rejected", edges: []*basetypes.Edge{{From: binding.ID, To: ownerB.ID, Kind: basetypes.EdgeParamOf}, {From: binding.ID, To: ownerA.ID, Kind: basetypes.EdgeParamOf}}, wantErr: ErrConflictingBindingOwners},
		{name: "invalid relation rejected", edges: []*basetypes.Edge{{From: local.ID, To: ownerA.ID, Kind: basetypes.EdgeParamOf}}, wantErr: ErrInvalidBindingOwnership},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateFinalGraphSnapshot(nodes, tc.edges)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("error = %v, want %v", err, tc.wantErr)
			}
		})
	}
}

func TestBindingOwnershipProjectionMatchesFullEdges(t *testing.T) {
	makeNode := func(kind basetypes.NodeKind, name string, line int) *basetypes.Node {
		node := &basetypes.Node{Kind: kind, Name: name, FilePath: "main.go", StartLine: line, ScopeID: "scope-a"}
		node.ID = basetypes.ToNode{NodeKind: kind, Name: name, FilePath: node.FilePath, StartLine: line, ScopeID: node.ScopeID, IsResolved: true}.ToNodeID()
		return node
	}
	binding := makeNode(basetypes.KindLocal, "value", 3)
	owner := makeNode(basetypes.KindFunction, "Run", 1)
	ownerB := makeNode(basetypes.KindFunction, "Other", 8)
	nodes := map[string]*basetypes.Node{binding.ID: binding, owner.ID: owner, ownerB.ID: ownerB}
	for _, edges := range [][]*basetypes.Edge{
		{{From: binding.ID, To: owner.ID, Kind: basetypes.EdgeMemberOf, SourceFile: "main.go", Line: 3, SourceCol: 5, Meta: map[string]any{"large": []any{"not retained"}}}},
		{{From: binding.ID, To: owner.ID, Kind: basetypes.EdgeParamOf, SourceFile: "main.go", Line: 3, SourceCol: 5}},
		{{From: binding.ID, To: "", Kind: basetypes.EdgeMemberOf, SourceFile: "main.go", Line: 3, SourceCol: 5}},
		{{From: binding.ID, To: ownerB.ID, Kind: basetypes.EdgeMemberOf}, {From: binding.ID, To: owner.ID, Kind: basetypes.EdgeMemberOf}},
	} {
		var records []bindingOwnershipRecord
		for _, edge := range edges {
			records = append(records, bindingOwnershipRecord{
				from: edge.From, to: edge.To, kind: edge.Kind,
				sourceFile: edge.SourceFile, line: edge.Line, sourceCol: edge.SourceCol,
			})
		}
		fullErr := validateBindingOwnership(nodes, edges)
		recordErr := validateBindingOwnershipRecords(nodes, records)
		if fullErr == nil || recordErr == nil {
			if fullErr != nil || recordErr != nil {
				t.Fatalf("full validation error = %v, projected validation error = %v", fullErr, recordErr)
			}
			continue
		}
		if fullErr.Error() != recordErr.Error() || errors.Is(fullErr, ErrInvalidBindingOwnership) != errors.Is(recordErr, ErrInvalidBindingOwnership) {
			t.Fatalf("full validation error = %v, projected validation error = %v", fullErr, recordErr)
		}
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

func TestValidatePersistedNodeRejectsMissingExternalQualName(t *testing.T) {
	node := &basetypes.Node{
		Kind: basetypes.KindFunction, Name: "Command", PkgName: "os/exec", Language: basetypes.LanguageGo,
		ScopeID: "scope-a", ResolutionState: basetypes.ResolutionExternal, DeclarationOrigin: basetypes.DeclarationSynthetic,
	}
	node.InitNodeID()
	if err := ValidatePersistedNode(node); !errors.Is(err, ErrPersistedExternalQualName) {
		t.Fatalf("error = %v, want %v", err, ErrPersistedExternalQualName)
	}
}

func TestValidateExternalNodeQualNameCoversUnscopedTypes(t *testing.T) {
	node := &basetypes.Node{
		ID: "legacy-type", Kind: basetypes.KindType, Name: "Settings", PkgName: "Newtonsoft.Json",
		ResolutionState: basetypes.ResolutionExternal, DeclarationOrigin: basetypes.DeclarationSynthetic,
	}
	if err := ValidateExternalNodeQualName(node); !errors.Is(err, ErrPersistedExternalQualName) {
		t.Fatalf("error = %v, want %v", err, ErrPersistedExternalQualName)
	}
	node.QualName = "Newtonsoft.Json.Settings"
	if err := ValidateExternalNodeQualName(node); err != nil {
		t.Fatalf("qualified external type rejected: %v", err)
	}
}
