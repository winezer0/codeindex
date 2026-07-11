package resolver

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// expoBridgeVia marks a synthesized JS→Expo-native call edge.
const expoBridgeVia = "expo.bridge"

// ResolveExpoModuleBridge 是 Expo Modules 的 framework-dispatch 合成器。
// Swift/Kotlin 抽取器在从 Expo DSL（Name / Function / AsyncFunction）解析出
// 的合成方法节点上打上 expo_module + expo_method 标记。JS/TS 抽取器已为
// `requireNativeModule('Foo').bar()` —— 规范的 Expo JS 消费形式 —— 发出了一条
// rn-native 占位调用边（Meta[basetypes.MetaVia]="rn.native"，rn_module + rn_method）。
// 本 pass 将二者连接：对每条这样的 JS 调用，它为该 (module, method) 的每个
// Expo 原生实现合成一条 calls 边。
//
// 全量重算且幂等：graph.AddEdge 按键去重，graph.EvictFile 在重建索引时双向
// 丢弃该边。边运行在 ast_inferred 等级，并携带 synthesizer 溯源。
//
// 返回合成的 Expo 桥接边数量。
func ResolveExpoModuleBridge(g graph_store.Store) int {
	if g == nil {
		return 0
	}

	type modKey struct{ module, method string }
	expoByKey := map[modKey][]*basetypes.Node{}
	for _, n := range nodesByKindsOrAll(g, basetypes.KindMethod) {
		if n == nil || n.Meta == nil {
			continue
		}
		mod, _ := n.Meta["expo_module"].(string)
		meth, _ := n.Meta["expo_method"].(string)
		if mod == "" || meth == "" {
			continue
		}
		expoByKey[modKey{mod, meth}] = append(expoByKey[modKey{mod, meth}], n)
	}
	if len(expoByKey) == 0 {
		return 0
	}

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
		for _, native := range expoByKey[modKey{mod, meth}] {
			if native.ID == "" || native.ID == e.From {
				continue
			}
			pk := pairKey{from: e.From, to: native.ID}
			if seenPair[pk] {
				continue
			}
			seenPair[pk] = true
			edge := &basetypes.Edge{
				From:            e.From,
				To:              native.ID,
				Kind:            basetypes.EdgeCalls,
				SourceFile:      e.SourceFile,
				Line:            e.Line,
				Confidence:      0.6,
				ConfidenceLabel: "",
				Origin:          basetypes.OriginASTInferred,
				Meta: map[string]any{
					basetypes.MetaVia:        expoBridgeVia,
					"expo_module":            mod,
					"expo_method":            meth,
					basetypes.MetaNativeLang: native.Language,
					MetaSynthesizedBy:        SynthExpoModules,
					MetaProvenance:           ProvenanceHeuristic,
				},
			}
			batch = append(batch, edge)
			synthesized++
		}
	}

	for _, e := range batch {
		g.AddEdge(e)
	}
	return synthesized
}
