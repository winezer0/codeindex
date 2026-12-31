package externalflow

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// TestOpaqueOutputCallPolicy verifies scope rejection and budget errors are never bypassed.
func TestOpaqueOutputCallPolicy(t *testing.T) {
	call := &basetypes.Edge{From: "owner"}
	port, read := &basetypes.Node{ID: "port"}, &basetypes.Node{ID: "read"}
	pass := materializer{}
	require.NoError(t, pass.addOpaqueOutputCall(t.Context(), call, port, read))
	sentinel := errors.New("scope failure")
	pass.policy.ValuesMatchOwner = func(context.Context, string, []string) (bool, error) { return false, sentinel }
	require.ErrorIs(t, pass.addOpaqueOutputCall(t.Context(), call, port, read), sentinel)
	pass.policy.ValuesMatchOwner = func(context.Context, string, []string) (bool, error) { return true, nil }
	pass.policy.Admit = func(string) error { return sentinel }
	require.ErrorIs(t, pass.addOpaqueOutputCall(t.Context(), call, port, read), sentinel)
}

func TestOpaqueOutputSharesInvocationAcrossReads(t *testing.T) {
	call := &basetypes.Edge{From: "owner", Meta: map[string]any{basetypes.MetaOccurrenceID: "actual"}}
	call.SetTarget(basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "emit", Language: basetypes.LanguagePHP})
	site := outputSite{owner: "owner", occurrence: "actual"}
	index := opaqueOutputIndex{
		ports:   map[string][]*basetypes.Node{"emit": {{ID: "port1"}, {ID: "port2"}}},
		markers: map[outputSite][]*basetypes.Node{site: {{ID: "marker"}}},
		reads:   map[outputSite][]*basetypes.Node{site: {{ID: "read1"}, {ID: "read2"}, {ID: "read3"}}},
	}
	graph := graph_memory.New()
	pass := materializer{graph: graph, policy: Policy{
		ValuesMatchOwner: func(context.Context, string, []string) (bool, error) { return true, nil },
		Admit:            func(string) error { return nil },
	}}
	require.NoError(t, pass.bindOpaqueOutputCall(t.Context(), index, call))
	edges, err := graph_store.ReadEdgesByKindStrict(t.Context(), graph, basetypes.EdgeValueFlow)
	require.NoError(t, err)
	got := map[string]bool{}
	for edge := range edges {
		got[edge.From+"->"+edge.To] = true
		require.Equal(t, basetypes.ValueProofCandidate, edge.Meta[basetypes.MetaValueProof])
	}
	require.Equal(t, map[string]bool{"port1->marker": true, "port2->marker": true,
		"marker->read1": true, "marker->read2": true, "marker->read3": true}, got)
	graph = graph_memory.New()
	pass.graph = graph
	index.ports["emit"] = index.ports["emit"][:1]
	index.reads[site] = index.reads[site][:1]
	require.NoError(t, pass.bindOpaqueOutputCall(t.Context(), index, call))
	edges, err = graph_store.ReadEdgesByKindStrict(t.Context(), graph, basetypes.EdgeValueFlow)
	require.NoError(t, err)
	got = map[string]bool{}
	for edge := range edges {
		got[edge.From+"->"+edge.To] = true
	}
	require.Equal(t, map[string]bool{"port1->read1": true}, got, "one-to-one output keeps the shorter path")
}

// TestOpaqueOutputOccurrencesPreserveStorageForm covers metadata before and after JSON storage.
func TestOpaqueOutputOccurrencesPreserveStorageForm(t *testing.T) {
	for _, test := range []struct {
		name string
		raw  any
		want []string
	}{
		{"memory", []string{"one", "two"}, []string{"one", "two"}},
		{"json", []any{"one", "two"}, []string{"one", "two"}},
		{"invalid", []any{"one", 3, ""}, []string{"one"}},
		{"missing", nil, nil},
	} {
		t.Run(test.name, func(t *testing.T) { require.Equal(t, test.want, opaqueOutputOccurrences(test.raw)) })
	}
}

// TestOpaqueOutputCallRequiresItsOwnOccurrence prevents unrelated calls or owners from being joined.
func TestOpaqueOutputCallRequiresItsOwnOccurrence(t *testing.T) {
	call := &basetypes.Edge{From: "owner", Meta: map[string]any{basetypes.MetaOccurrenceID: "actual"}}
	call.SetTarget(basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "emit", Language: basetypes.LanguagePHP})
	port, read := &basetypes.Node{ID: "port"}, &basetypes.Node{ID: "read"}
	index := opaqueOutputIndex{ports: map[string][]*basetypes.Node{"emit": {port}},
		reads: map[outputSite][]*basetypes.Node{{owner: "owner", occurrence: "other"}: {read}}}
	sentinel := errors.New("matched")
	pass := materializer{policy: Policy{ValuesMatchOwner: func(context.Context, string, []string) (bool, error) { return false, sentinel }}}
	require.NoError(t, pass.bindOpaqueOutputCall(t.Context(), index, call))
	index.reads[outputSite{owner: "other", occurrence: "actual"}] = []*basetypes.Node{read}
	require.NoError(t, pass.bindOpaqueOutputCall(t.Context(), index, call))
	index.reads[outputSite{owner: "owner", occurrence: "actual"}] = []*basetypes.Node{read}
	require.ErrorIs(t, pass.bindOpaqueOutputCall(t.Context(), index, call), sentinel)
	declaration := &basetypes.Node{Kind: basetypes.KindFunction, Name: "emit", Language: basetypes.LanguagePHP}
	resolved := declaration.InitNodeID()
	pass.callees = map[string]*basetypes.Node{resolved: declaration}
	call.SetTargetID(resolved)
	port.Meta = map[string]any{basetypes.MetaCallerCallable: "different"}
	require.NoError(t, pass.bindOpaqueOutputCall(t.Context(), index, call))
	port.Meta[basetypes.MetaCallerCallable] = resolved
	require.ErrorIs(t, pass.bindOpaqueOutputCall(t.Context(), index, call), sentinel)
	require.Equal(t, "emit", opaqueOutputName(`Vendor\EMIT`))
	call.SetTarget(basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "$callback", Language: basetypes.LanguagePHP})
	index.allPorts = []*basetypes.Node{port}
	require.ErrorIs(t, pass.bindOpaqueOutputCall(t.Context(), index, call), sentinel, "dynamic function keeps unknown cross-file candidates")
	call.SetTarget(basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "*", Language: basetypes.LanguagePHP})
	call.Meta[basetypes.MetaDynamicMechanism] = string(basetypes.DynamicMechanismFunctionPointer)
	require.ErrorIs(t, pass.bindOpaqueOutputCall(t.Context(), index, call), sentinel, "function-pointer wildcard keeps candidates")
	delete(call.Meta, basetypes.MetaDynamicMechanism)
	require.NoError(t, pass.bindOpaqueOutputCall(t.Context(), index, call), "unexplained wildcard does not expand candidates")
	call.SetTarget(basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "$callback", Language: basetypes.LanguagePHP})
	delete(index.reads, outputSite{owner: "owner", occurrence: "actual"})
	require.NoError(t, pass.bindOpaqueOutputCall(t.Context(), index, call), "dynamic candidates still require the actual call occurrence")
	index.reads[outputSite{owner: "owner", occurrence: "actual"}] = []*basetypes.Node{read}
	call.SetTarget(basetypes.ToNode{NodeKind: basetypes.KindMethod, Method: "$name", TypeName: "Example", Language: basetypes.LanguagePHP})
	index.methods = []*basetypes.Node{port}
	require.ErrorIs(t, pass.bindOpaqueOutputCall(t.Context(), index, call), sentinel, "dynamic method considers method output ports")
	index.methods = nil
	require.NoError(t, pass.bindOpaqueOutputCall(t.Context(), index, call), "dynamic method does not consider unrelated function ports")
	call.SetTarget(basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "name", Method: "name", TypeName: "*", Language: basetypes.LanguagePHP})
	call.Meta[basetypes.MetaDynamicMechanism] = string(basetypes.DynamicMechanismDynamicProperty)
	index.methods = []*basetypes.Node{port}
	require.ErrorIs(t, pass.bindOpaqueOutputCall(t.Context(), index, call), sentinel, "dynamic instance method uses its dispatch evidence")
	delete(call.Meta, basetypes.MetaDynamicMechanism)
	require.NoError(t, pass.bindOpaqueOutputCall(t.Context(), index, call), "ordinary method names do not become wildcard candidates")
}
