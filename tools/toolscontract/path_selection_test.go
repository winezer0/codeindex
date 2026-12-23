package toolscontract

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestEntryProjectionRequiresAuthoritativeBindings checks canonical roots and complete occurrences.
func TestEntryProjectionRequiresAuthoritativeBindings(t *testing.T) {
	binding := basetypes.NewAuthoritativeRouteBinding("main.go", 8, "dispatch", "route", "handler")
	path := GraphPath{NodeIDs: []string{"route", "handler", "sink"}, Confidence: .8, Edges: []EdgeInfo{
		{From: "route", To: "handler", Kind: basetypes.EdgeRouteToHandler, SourceFile: "main.go", Line: 8, SourceCol: 2, Meta: basetypes.ApplyFrameworkBinding(nil, binding)},
		{From: "handler", To: "sink", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 15, SourceCol: 3},
	}}
	root := NodeInfo{ID: "route", Kind: basetypes.KindContract}
	path.Edges[0].FrameworkBindingKind = string(binding.Kind)
	path.Edges[0].FrameworkRegistrationID = binding.RegistrationID
	path.Edges[0].FrameworkRuntimeEntryID = binding.RuntimeEntryID
	path.Edges[0].FrameworkSourceContractID = binding.SourceContractID
	path.Edges[0].FrameworkTargetCallableID = binding.TargetCallableID
	path.Edges[0].FrameworkDispatchID = binding.DispatchID
	path.Edges[0].FrameworkBindingStatus = string(binding.Status)
	got := EntryFromPath(path, root, "execution", "stable")
	require.True(t, got.Canonical)
	require.Equal(t, "main.go", got.FilePath)
	require.Equal(t, 8, got.Line)
	require.Equal(t, "execution", got.GroupKey)
	require.Equal(t, "stable", got.StableKey)
	require.Equal(t, path.NodeIDs, got.Nodes)
	require.NotEmpty(t, got.BindingKey)
	first, err := path.Edges[0].EvidenceIdentity()
	require.NoError(t, err)
	second, err := path.Edges[1].EvidenceIdentity()
	require.NoError(t, err)
	require.Equal(t, []string{first, second}, got.Occurrences)
	for _, test := range []struct {
		name   string
		change func(*GraphPath)
	}{
		{"no edges", func(p *GraphPath) { p.Edges = nil }},
		{"unknown binding", func(p *GraphPath) { p.Edges[0].Meta = nil }},
		{"wrong handler", func(p *GraphPath) { p.NodeIDs = []string{"route", "other", "sink"} }},
		{"unknown position", func(p *GraphPath) { p.Edges[1].SourceCol = 0; p.Edges[0].Meta = nil }},
	} {
		t.Run(test.name, func(t *testing.T) {
			copy := path
			copy.Edges = append([]EdgeInfo(nil), path.Edges...)
			test.change(&copy)
			projected := EntryFromPath(copy, root, "execution", "stable")
			require.False(t, projected.Canonical)
			require.Empty(t, projected.BindingKey)
		})
	}
	require.Empty(t, EntryFromPath(GraphPath{}, NodeInfo{}, "", "").RootID)
}
