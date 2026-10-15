package indexer_test

import (
	"strings"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestIndexJavaReflectionAndQualifiedInterfaces checks the persisted graph identities.
func TestIndexJavaReflectionAndQualifiedInterfaces(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "java-reflection-interfaces", DefaultConfig())
	wantInterfaces := map[string]bool{"alpha.Reader": false, "beta.Reader": false}
	ordinary := false
	shadowed := false
	extends := false
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || !strings.HasSuffix(edge.SourceFile, "Use.java") {
			continue
		}
		if edge.Kind == basetypes.EdgeImplements {
			target := basetypes.ToNodeFromID(edge.To)
			if _, ok := wantInterfaces[target.PkgName]; ok {
				wantInterfaces[target.PkgName] = true
			}
		}
		if edge.Kind == basetypes.EdgeExtends {
			target := basetypes.ToNodeFromID(edge.To)
			if target.Name == "Base" && target.PkgName == "alpha.Base" {
				extends = true
			}
		}
		if edge.Kind != basetypes.EdgeCalls {
			continue
		}
		if edge.Line == 5 && basetypes.ToNodeFromID(edge.To).Name == "forName" {
			ordinary = true
			if edge.Meta[basetypes.MetaDynamicMechanism] != nil {
				t.Errorf("ordinary call has dynamic mechanism: %+v", edge)
			}
		}
		if edge.Line == 8 && basetypes.ToNodeFromID(edge.To).Name == "forName" {
			shadowed = true
			if edge.Meta[basetypes.MetaDynamicMechanism] != nil {
				t.Errorf("shadowed Class call has dynamic mechanism: %+v", edge)
			}
		}
	}
	for name, found := range wantInterfaces {
		if !found {
			t.Errorf("missing qualified interface %s", name)
		}
	}
	if !extends {
		t.Error("missing qualified superclass target")
	}
	if !ordinary || !shadowed {
		t.Errorf("persisted ordinary=%v shadowed=%v", ordinary, shadowed)
	}
}
