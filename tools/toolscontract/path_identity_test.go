package toolscontract

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestEvidencePathIdentity keeps occurrence and argument slots while ignoring path labels.
func TestEvidencePathIdentity(t *testing.T) {
	base := GraphPath{NodeIDs: []string{"a", "b"}, Edges: []EdgeInfo{{From: "a", To: "b", Kind: basetypes.EdgeArgOf, Line: 10, HasArgIndex: true, ArgIndex: 1}}}
	want, err := EvidencePathID(base)
	require.NoError(t, err)
	for _, test := range []struct {
		name   string
		change func(*GraphPath)
	}{
		{"call location", func(p *GraphPath) { p.Edges[0].Line++ }},
		{"argument", func(p *GraphPath) { p.Edges[0].ArgIndex++ }},
		{"origin", func(p *GraphPath) { p.Edges[0].Origin = "test-origin" }},
	} {
		t.Run(test.name, func(t *testing.T) {
			other := CloneGraphPath(base)
			test.change(&other)
			got, err := EvidencePathID(other)
			require.NoError(t, err)
			require.NotEqual(t, want, got)
		})
	}
	other := CloneGraphPath(base)
	other.ID, other.Explanations = "different", []string{"annotation"}
	got, err := EvidencePathID(other)
	require.NoError(t, err)
	require.Equal(t, want, got)
	require.True(t, ContainsEvidencePath(base, other))
	other.Edges[0].To = "missing"
	_, err = EvidencePathID(other)
	require.Error(t, err)
	require.False(t, ContainsEvidencePath(base, other))
	_, err = EvidencePathID(GraphPath{})
	require.Error(t, err)
}

// TestContainsEvidencePath distinguishes continuous fragments from internal shortcuts.
func TestContainsEvidencePath(t *testing.T) {
	path := GraphPath{NodeIDs: []string{"a", "b", "c"}, Edges: []EdgeInfo{{From: "a", To: "b"}, {From: "b", To: "c"}}}
	require.True(t, ContainsEvidencePath(path, GraphPath{NodeIDs: []string{"b", "c"}, Edges: path.Edges[1:]}))
	require.False(t, ContainsEvidencePath(path, GraphPath{NodeIDs: []string{"a", "c"}, Edges: []EdgeInfo{{From: "a", To: "c"}}}))
	require.False(t, ContainsEvidencePath(GraphPath{}, path))
}
