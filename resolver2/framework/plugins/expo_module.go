package plugins

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver2/core"
	"github.com/winezer0/codeindex/resolver2/synth"
	"github.com/winezer0/parser/basetypes"
)

// expoBridgeVia marks a synthesized JS→Expo-native call edge.
const expoBridgeVia = "expo.bridge"

// ExpoModuleBridge 是处理 Expo Modules 框架派发合成的 core.Resolver。
//
// Swift/Kotlin 提取器将从 Expo DSL（Name / Function / AsyncFunction）解码的
// 合成方法节点标记上 expo_module + expo_method 标记。JS/TS 提取器已为标准的
// requireNativeModule('Foo').bar() Expo JS 消费形式发出 rn.native 占位调用边
//（Meta[basetypes.MetaVia]="rn.native", rn_module + rn_method）。
// 此 pass 连接两者：对于每个此类 JS 调用，它为每个该 (模块, 方法) 的
// Expo 原生实现合成一条 calls 边。
//
// 完全重新计算且幂等：graph.AddEdge 按键去重，graph.EvictFile 在任一端点文件
// 重新索引时丢弃两个方向的边。边以 ast_inferred 置信度运行并携带完整的合成器出处信息。
//
// Run 返回合成的 Expo 桥接边数量。
var ExpoModuleBridge core.Resolver = core.NewNamedResolver(
	synth.SynthExpoModules,
	core.ResolverFunc(resolveExpoModuleBridge),
)

// resolveExpoModuleBridge runs the Expo Modules bridge synthesis pass over g.
func resolveExpoModuleBridge(g graph_store.Store) int {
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
					synth.MetaSynthesizedBy:  synth.SynthExpoModules,
					synth.MetaProvenance:     synth.ProvenanceHeuristic,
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
