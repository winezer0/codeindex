package plugins

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver2/synth"
	"github.com/winezer0/parser/basetypes"
)

func fabricSpecNode(g graph_store.Store, id, component string) {
	g.AddNode(&basetypes.Node{
		ID: id, Kind: basetypes.KindType, Name: component, FilePath: id, StartLine: 1,
		Language: "typescript", Meta: map[string]any{"fabric_component": component},
	})
}

func fabricNativeNode(g graph_store.Store, id, lang, component string) {
	g.AddNode(&basetypes.Node{
		ID: id, Kind: basetypes.KindType, Name: component, FilePath: id, StartLine: 1,
		Language: lang, Meta: map[string]any{"fabric_component": component, "fabric_native": lang},
	})
}

func fabricBridge(g graph_store.Store, from, to string) *basetypes.Edge {
	for _, e := range g.GetOutEdges(from) {
		if e.To == to && e.Kind == basetypes.EdgeReferences && e.Meta != nil {
			if v, _ := e.Meta[basetypes.MetaVia].(string); v == fabricBridgeVia {
				return e
			}
		}
	}
	return nil
}

func TestResolveFabricComponents_BindsSpecToNative(t *testing.T) {
	g := graph_memory.New()
	// TS spec uses RCTColorView; native managers normalize to the same.
	fabricSpecNode(g, "ColorViewNativeComponent.ts::fabric:RCTColorView", "RCTColorView")
	fabricNativeNode(g, "RCTColorViewManager.m::fabric:RCTColorView", "objc", "RCTColorView")
	fabricNativeNode(g, "ColorViewManager.java::fabric:RCTColorView", "java", "RCTColorView")

	n := FabricComponents.Run(g)
	assert.Equal(t, 1, n, "one spec bound (to two native managers)")

	objc := fabricBridge(g, "ColorViewNativeComponent.ts::fabric:RCTColorView", "RCTColorViewManager.m::fabric:RCTColorView")
	require.NotNil(t, objc)
	assert.Equal(t, synth.SynthFabric, objc.Meta[synth.MetaSynthesizedBy])
	require.NotNil(t, fabricBridge(g, "RCTColorViewManager.m::fabric:RCTColorView", "ColorViewNativeComponent.ts::fabric:RCTColorView"), "bidirectional")
	require.NotNil(t, fabricBridge(g, "ColorViewNativeComponent.ts::fabric:RCTColorView", "ColorViewManager.java::fabric:RCTColorView"))
}

func TestResolveFabricComponents_NormalizedMatch(t *testing.T) {
	g := graph_memory.New()
	// Spec drops the RCT prefix; native keeps it — normalization bridges.
	fabricSpecNode(g, "spec.ts::fabric:ColorView", "ColorView")
	fabricNativeNode(g, "mgr.m::fabric:RCTColorView", "objc", "RCTColorView")
	assert.Equal(t, 1, FabricComponents.Run(g))
	assert.NotNil(t, fabricBridge(g, "spec.ts::fabric:ColorView", "mgr.m::fabric:RCTColorView"))
}

func TestResolveFabricComponents_NoMatch(t *testing.T) {
	g := graph_memory.New()
	fabricSpecNode(g, "spec.ts::fabric:ColorView", "ColorView")
	fabricNativeNode(g, "mgr.m::fabric:Slider", "objc", "Slider")
	assert.Equal(t, 0, FabricComponents.Run(g))
}
