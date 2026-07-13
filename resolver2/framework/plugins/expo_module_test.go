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

func expoNativeNode(g graph_store.Store, id, lang, module, method string) {
	g.AddNode(&basetypes.Node{
		ID: id, Kind: basetypes.KindMethod, Name: lastSeg(id),
		FilePath: id, StartLine: 1, Language: lang,
		Meta: map[string]any{"expo_module": module, "expo_method": method},
	})
}

// expoJSCall adds a JS caller plus the rn.native placeholder edge a
// requireNativeModule('mod').method() call produces.
func expoJSCall(g graph_store.Store, callerID, module, method string) {
	g.AddNode(&basetypes.Node{ID: callerID, Kind: basetypes.KindFunction, Name: lastSeg(callerID), FilePath: "app.ts", Language: "typescript"})
	g.AddEdge(&basetypes.Edge{
		From: callerID, To: "UNRS::rn::" + module + "::" + method,
		Kind: basetypes.EdgeCalls, SourceFile: "app.ts", Line: 4,
		Meta: map[string]any{basetypes.MetaVia: basetypes.ViaRNNative, basetypes.MetaRNModule: module, basetypes.MetaRNMethod: method},
	})
}

func expoBridgeEdge(g graph_store.Store, from, to string) *basetypes.Edge {
	for _, e := range g.GetOutEdges(from) {
		if e.To == to && e.Kind == basetypes.EdgeCalls && e.Meta != nil {
			if v, _ := e.Meta[basetypes.MetaVia].(string); v == expoBridgeVia {
				return e
			}
		}
	}
	return nil
}

func TestResolveExpoModuleBridge_Pairs(t *testing.T) {
	g := graph_memory.New()
	expoJSCall(g, "app.ts::useMath", "Math", "add")
	expoNativeNode(g, "ios/MathModule.swift::expo:Math:add", "swift", "Math", "add")
	expoNativeNode(g, "android/MathModule.kt::expo:Math:add", "kotlin", "Math", "add")

	n := ExpoModuleBridge.Run(g)
	assert.Equal(t, 2, n, "JS call bridges to both the Swift and Kotlin Expo impls")

	sw := expoBridgeEdge(g, "app.ts::useMath", "ios/MathModule.swift::expo:Math:add")
	require.NotNil(t, sw)
	assert.Equal(t, synth.SynthExpoModules, sw.Meta[synth.MetaSynthesizedBy])
	assert.Equal(t, "swift", sw.Meta[basetypes.MetaNativeLang])
	require.NotNil(t, expoBridgeEdge(g, "app.ts::useMath", "android/MathModule.kt::expo:Math:add"))
}

func TestResolveExpoModuleBridge_NoMatch(t *testing.T) {
	g := graph_memory.New()
	expoJSCall(g, "app.ts::useMath", "Math", "add")
	expoNativeNode(g, "ios/Other.swift::expo:Other:sub", "swift", "Other", "sub")
	assert.Equal(t, 0, ExpoModuleBridge.Run(g))
}
