package graph_memory

import (
	"testing"

	"github.com/winezer0/codeindex/parser/basetypes"
)

// TestStats_ExcludesProxyNodes asserts cross-daemon federation proxy nodes
// are never counted in Graph.Stats.
func TestStats_ExcludesProxyNodes(t *testing.T) {
	g := New()
	g.AddNode(&basetypes.Node{ID: "local/a.go::Foo", Kind: basetypes.KindFunction, Name: "Foo", Language: "go"})
	g.AddNode(&basetypes.Node{
		ID:     basetypes.ProxyNodeID("remoteB", "b/x.go::Bar"),
		Kind:   basetypes.KindFunction,
		Name:   "Bar",
		Origin: "remote:remoteB",
		Stub:   true,
	})

	st := g.Stats()
	if st.TotalNodes != 1 {
		t.Errorf("Stats.TotalNodes = %d, want 1 (proxy node excluded)", st.TotalNodes)
	}
	if st.ByKind["function"] != 1 {
		t.Errorf("ByKind[function] = %d, want 1 (proxy node excluded)", st.ByKind["function"])
	}
}
