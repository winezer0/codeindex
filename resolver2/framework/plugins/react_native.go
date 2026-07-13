package plugins

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver2/core"
	"github.com/winezer0/codeindex/resolver2/synth"
	"github.com/winezer0/parser/basetypes"
)

// ReactNativeBridge 是 React Native 桥的 framework-dispatch 合成器。
// JS/TS 抽取器为每条 `NativeModules.<module>.<method>()` /
// `requireNativeModule(...)` / `TurboModuleRegistry.get(...)` 调用发出一条
// 占位调用边（Meta[basetypes.MetaVia]="rn.native"，携带 rn_module + rn_method）。Objective-C
// 和 Java 抽取器在实现这些模块的原生方法节点上打上 rn_module + rn_method
// （iOS 上为 RCT_EXPORT_METHOD / RCT_REMAP_METHOD，Android 上为 @ReactMethod）。
// 本 pass 将二者连接：对每条 JS 调用，它为该 (module, method) 的每个原生实现
// 合成一条 calls 边——通常是两条，iOS 与 Android 两侧——使 JS 调用解析到运行它的
// 原生代码，而原生方法（否则无人引用）也展示其 JS 调用方。
//
// 全量重算且幂等：边从占位标记与原生 metadata 重新推导，graph.AddEdge 按键去重，
// 且 graph.EvictFile 在任一侧文件重建索引时双向丢弃合成边。边运行在 ast_inferred
// 等级，并携带 synthesizer 溯源。
//
// 返回合成的原生桥接边数量。
// 框架特定：React Native
var ReactNativeBridge core.Resolver = core.NewNamedResolver(
	synth.SynthReactNative,
	core.ResolverFunc(resolveReactNativeBridge),
)

// resolveReactNativeBridge 执行合成 pass，返回落定的桥接边数量。
func resolveReactNativeBridge(g graph_store.Store) int {
	if g == nil {
		return 0
	}

	type modKey struct{ module, method string }
	nativeByKey := map[modKey][]*basetypes.Node{}
	for _, n := range nodesByKindsOrAll(g, basetypes.KindMethod) {
		if n == nil || n.Meta == nil {
			continue
		}
		mod, _ := n.Meta[basetypes.MetaRNModule].(string)
		meth, _ := n.Meta[basetypes.MetaRNMethod].(string)
		if mod == "" || meth == "" {
			continue
		}
		k := modKey{mod, meth}
		nativeByKey[k] = append(nativeByKey[k], n)
	}
	if len(nativeByKey) == 0 {
		return 0
	}

	// Dedupe (callerID → nativeID) so a caller invoking the same native
	// method from several lines yields one edge per implementation.
	type pairKey struct{ from, to string }
	seenPair := map[pairKey]bool{}
	var batch []*basetypes.Edge
	synthesized := 0
	for e := range g.EdgesByKind(basetypes.EdgeCalls) {
		if e == nil || e.Meta == nil || e.From == "" {
			continue
		}
		if v, _ := e.Meta[basetypes.MetaVia].(string); v != basetypes.ViaRNNative {
			continue
		}
		mod, _ := e.Meta[basetypes.MetaRNModule].(string)
		meth, _ := e.Meta[basetypes.MetaRNMethod].(string)
		if mod == "" || meth == "" {
			continue
		}
		for _, native := range nativeByKey[modKey{mod, meth}] {
			if native.ID == "" || native.ID == e.From {
				continue
			}
			pk := pairKey{from: e.From, to: native.ID}
			if seenPair[pk] {
				continue
			}
			seenPair[pk] = true
			batch = append(batch, &basetypes.Edge{
				From:            e.From,
				To:              native.ID,
				Kind:            basetypes.EdgeCalls,
				SourceFile:      e.SourceFile,
				Line:            e.Line,
				Confidence:      0.6,
				ConfidenceLabel: "",
				Origin:          basetypes.OriginASTInferred,
				Meta: map[string]any{
					basetypes.MetaVia:        basetypes.ViaRNBridge,
					basetypes.MetaRNModule:   mod,
					basetypes.MetaRNMethod:   meth,
					basetypes.MetaNativeLang: native.Language,
					synth.MetaSynthesizedBy:  synth.SynthReactNative,
					synth.MetaProvenance:     synth.ProvenanceHeuristic,
				},
			})
			synthesized++
		}
	}

	for _, e := range batch {
		g.AddEdge(e)
	}
	return synthesized
}
