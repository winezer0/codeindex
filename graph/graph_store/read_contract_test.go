package graph_store

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/winezer0/parser/basetypes"
)

type ownershipReader struct {
	ContextReader
	edges []*basetypes.Edge
	err   error
}

type strictEdgeReader struct {
	ContextReader
	edges   []*basetypes.Edge
	edgeMap map[string][]*basetypes.Edge
}

func (r strictEdgeReader) GetOutEdgesContext(context.Context, string) ([]*basetypes.Edge, error) {
	return r.edges, nil
}
func (r strictEdgeReader) GetInEdgesContext(context.Context, string) ([]*basetypes.Edge, error) {
	return r.edges, nil
}
func (r strictEdgeReader) GetOutEdgesByNodeIDsContext(context.Context, []string) (map[string][]*basetypes.Edge, error) {
	return r.edgeMap, nil
}
func (r strictEdgeReader) GetInEdgesByNodeIDsContext(context.Context, []string) (map[string][]*basetypes.Edge, error) {
	return r.edgeMap, nil
}
func (r strictEdgeReader) AllEdgesContext(context.Context) ([]*basetypes.Edge, error) {
	return r.edges, nil
}
func (r strictEdgeReader) EdgesByKindContext(context.Context, basetypes.EdgeKind) ([]*basetypes.Edge, error) {
	return r.edges, nil
}
func (r strictEdgeReader) EdgesWithUnresolvedTargetContext(context.Context) ([]*basetypes.Edge, error) {
	return r.edges, nil
}

func (r ownershipReader) GetOutEdgesContext(context.Context, string) ([]*basetypes.Edge, error) {
	return r.edges, r.err
}

func TestCheckedEdgesRequiresOrigin(t *testing.T) {
	edge := &basetypes.Edge{From: "binding", To: "owner", Kind: basetypes.EdgeMemberOf}
	values, err := checkedEdges([]*basetypes.Edge{edge}, nil)
	if values != nil || !errors.Is(err, ErrEdgeOriginMissing) {
		t.Fatalf("checkedEdges() = %#v, %v", values, err)
	}
}

func TestCheckedEdgesPreservesValidValuesAndBackendErrors(t *testing.T) {
	valid := []*basetypes.Edge{{From: "binding", To: "owner", Kind: basetypes.EdgeMemberOf, Origin: basetypes.OriginASTResolved}}
	values, err := checkedEdges(valid, nil)
	if err != nil || !reflect.DeepEqual(values, valid) {
		t.Fatalf("checkedEdges(valid) = %#v, %v", values, err)
	}
	backendErr := errors.New("read failed")
	values, err = checkedEdges(valid, backendErr)
	if values != nil || !errors.Is(err, backendErr) {
		t.Fatalf("checkedEdges(error) = %#v, %v", values, err)
	}
}

func TestStrictEdgeReadersRejectMissingOrigin(t *testing.T) {
	ctx := context.Background()
	edge := &basetypes.Edge{From: "binding", To: "owner", Kind: basetypes.EdgeMemberOf}
	reader := strictEdgeReader{edges: []*basetypes.Edge{edge}, edgeMap: map[string][]*basetypes.Edge{"binding": {edge}}}
	cases := []struct {
		name string
		read func() error
	}{
		{name: "out edges", read: func() error { _, err := ReadOutEdgesStrict(ctx, reader, "binding"); return err }},
		{name: "in edges", read: func() error { _, err := ReadInEdgesStrict(ctx, reader, "owner"); return err }},
		{name: "out edge batches", read: func() error { _, err := ReadOutEdgesByNodeIDsStrict(ctx, reader, []string{"binding"}); return err }},
		{name: "in edge batches", read: func() error { _, err := ReadInEdgesByNodeIDsStrict(ctx, reader, []string{"owner"}); return err }},
		{name: "all edges", read: func() error { _, err := ReadAllEdgesStrict(ctx, reader); return err }},
		{name: "edges by kind", read: func() error { _, err := ReadEdgesByKindStrict(ctx, reader, basetypes.EdgeMemberOf); return err }},
		{name: "unresolved edges", read: func() error { _, err := ReadEdgesWithUnresolvedTargetStrict(ctx, reader); return err }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.read(); !errors.Is(err, ErrEdgeOriginMissing) {
				t.Fatalf("error = %v, want %v", err, ErrEdgeOriginMissing)
			}
		})
	}
}

func TestBindingOwnerStrict(t *testing.T) {
	ctx := context.Background()
	edge := func(kind basetypes.EdgeKind, owner string) *basetypes.Edge {
		return &basetypes.Edge{From: "binding", To: owner, Kind: kind, Origin: basetypes.OriginASTResolved}
	}
	cases := []struct {
		name       string
		edges      []*basetypes.Edge
		want       string
		wantOwners []string
		wantErr    error
	}{
		{name: "missing owner"},
		{name: "member owner", edges: []*basetypes.Edge{edge(basetypes.EdgeMemberOf, "owner-a")}, want: "owner-a"},
		{name: "parameter owner", edges: []*basetypes.Edge{edge(basetypes.EdgeParamOf, "owner-a")}, want: "owner-a"},
		{name: "duplicate owner", edges: []*basetypes.Edge{edge(basetypes.EdgeMemberOf, "owner-a"), edge(basetypes.EdgeMemberOf, "owner-a")}, want: "owner-a"},
		{name: "conflicting owners", edges: []*basetypes.Edge{edge(basetypes.EdgeParamOf, "owner-b"), edge(basetypes.EdgeMemberOf, "owner-a")}, wantOwners: []string{"owner-a", "owner-b"}, wantErr: ErrConflictingBindingOwners},
		{name: "missing origin", edges: []*basetypes.Edge{{From: "binding", To: "owner-a", Kind: basetypes.EdgeMemberOf}}, wantErr: ErrEdgeOriginMissing},
		{name: "empty owner", edges: []*basetypes.Edge{edge(basetypes.EdgeMemberOf, "")}, wantErr: ErrInvalidBindingOwnership},
		{name: "wrong source", edges: []*basetypes.Edge{{From: "other", To: "owner-a", Kind: basetypes.EdgeMemberOf, Origin: basetypes.OriginASTResolved}}, wantErr: ErrInvalidBindingOwnership},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := BindingOwnerStrict(ctx, ownershipReader{edges: tc.edges}, "binding")
			if !errors.Is(err, tc.wantErr) || got != tc.want {
				t.Fatalf("BindingOwnerStrict() = %q, %v", got, err)
			}
			if tc.wantOwners == nil {
				return
			}
			var conflict *BindingOwnerConflictError
			if !errors.As(err, &conflict) || conflict.BindingID != "binding" || !reflect.DeepEqual(conflict.Owners, tc.wantOwners) {
				t.Fatalf("conflict = %#v", conflict)
			}
		})
	}
}
