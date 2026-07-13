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

// rnNativeMethod adds a native (objc/java) method node carrying RN bridge
// metadata.
func rnNativeMethod(g graph_store.Store, id, lang, module, method string) {
	g.AddNode(&basetypes.Node{
		ID: id, Kind: basetypes.KindMethod, Name: lastSeg(id),
		FilePath: id, StartLine: 1, Language: lang,
		Meta: map[string]any{basetypes.MetaRNModule: module, basetypes.MetaRNMethod: method},
	})
}

// rnJSCall adds a JS caller plus its rn.native placeholder call edge.
func rnJSCall(g graph_store.Store, callerID, module, method string) {
	g.AddNode(&basetypes.Node{ID: callerID, Kind: basetypes.KindFunction, Name: lastSeg(callerID), FilePath: "app.js", Language: "javascript"})
	g.AddEdge(&basetypes.Edge{
		From: callerID, To: "UNRS::rn::" + module + "::" + method,
		Kind: basetypes.EdgeCalls, SourceFile: "app.js", Line: 3,
		Meta: map[string]any{basetypes.MetaVia: basetypes.ViaRNNative, basetypes.MetaRNModule: module, basetypes.MetaRNMethod: method},
	})
}

// rnBridgeEdge returns the synthesized RN bridge calls edge between from
// and to, or nil.
func rnBridgeEdge(g graph_store.Store, from, to string) *basetypes.Edge {
	for _, e := range g.GetOutEdges(from) {
		if e.To == to && e.Kind == basetypes.EdgeCalls && e.Meta != nil {
			if v, _ := e.Meta[basetypes.MetaVia].(string); v == basetypes.ViaRNBridge {
				return e
			}
		}
	}
	return nil
}

func TestReactNativeBridge_BothPlatforms(t *testing.T) {
	g := graph_memory.New()
	rnJSCall(g, "app.js::go", "Calendar", "createEvent")
	rnNativeMethod(g, "ios/Calendar.m::createEvent:location:", "objc", "Calendar", "createEvent")
	rnNativeMethod(g, "android/Calendar.java::CalendarModule.createEvent", "java", "Calendar", "createEvent")

	n := ReactNativeBridge.Run(g)
	assert.Equal(t, 2, n, "a JS call bridges to both the iOS and Android native impls")

	ios := rnBridgeEdge(g, "app.js::go", "ios/Calendar.m::createEvent:location:")
	require.NotNil(t, ios)
	assert.Equal(t, "objc", ios.Meta[basetypes.MetaNativeLang])
	assert.Equal(t, synth.SynthReactNative, ios.Meta[synth.MetaSynthesizedBy])
	assert.Equal(t, basetypes.OriginASTInferred, ios.Origin)

	android := rnBridgeEdge(g, "app.js::go", "android/Calendar.java::CalendarModule.createEvent")
	require.NotNil(t, android)
	assert.Equal(t, "java", android.Meta[basetypes.MetaNativeLang])
}

func TestReactNativeBridge_NoNativeNoEdge(t *testing.T) {
	g := graph_memory.New()
	rnJSCall(g, "app.js::go", "Calendar", "createEvent")
	rnNativeMethod(g, "ios/Other.m::doThing", "objc", "Other", "doThing")
	assert.Equal(t, 0, ReactNativeBridge.Run(g))
}

func TestReactNativeBridge_Idempotent(t *testing.T) {
	g := graph_memory.New()
	rnJSCall(g, "app.js::go", "Calendar", "createEvent")
	rnNativeMethod(g, "ios/Calendar.m::createEvent:", "objc", "Calendar", "createEvent")
	first := ReactNativeBridge.Run(g)
	second := ReactNativeBridge.Run(g)
	assert.Equal(t, first, second)
	count := 0
	for e := range g.EdgesByKind(basetypes.EdgeCalls) {
		if e != nil && e.Meta != nil {
			if v, _ := e.Meta[basetypes.MetaVia].(string); v == basetypes.ViaRNBridge {
				count++
			}
		}
	}
	assert.Equal(t, 1, count)
}
