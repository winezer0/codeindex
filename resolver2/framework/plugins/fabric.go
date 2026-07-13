package plugins

import (
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver2/core"
	"github.com/winezer0/codeindex/resolver2/synth"
	"github.com/winezer0/parser/basetypes"
)

// fabricBridgeVia marks a synthesized Fabric spec↔native-view-manager edge.
const fabricBridgeVia = "fabric.component"

// FabricComponents 是处理 Fabric / Codegen 视图组件框架派发合成的 core.Resolver。
//
// TS 提取器为每个 codegenNativeComponent<Props>('Name') spec 发出一个节点
//（Meta kind_type 带 fabric_component，加上来自 DirectEventHandler 属性的 fabric_events）；
// ObjC 和 Java 提取器为每个原生视图管理器发出一个节点
//（kind_type 带从管理器类名派生的 fabric_component，加上 fabric_props）。
// 此 pass 通过组件名称将 specs 绑定到其原生实现，使用双向 EdgeReferences 桥接边，
// 使得 Fabric 组件 specs 解析到渲染它们的原生代码。
//
// 完全重新计算且幂等：graph.AddEdge 按键去重，graph.EvictFile 在任一端点文件
// 重新索引时丢弃两个方向的桥接边。边以 ast_inferred 置信度运行并携带完整的合成器出处信息。
//
// Run 返回绑定到至少一个原生视图管理器的 Fabric specs 数量。
var FabricComponents core.Resolver = core.NewNamedResolver(
	synth.SynthFabric,
	core.ResolverFunc(resolveFabricComponents),
)

// resolveFabricComponents runs the Fabric component bridge synthesis pass over g.
func resolveFabricComponents(g graph_store.Store) int {
	if g == nil {
		return 0
	}

	var specs []*basetypes.Node
	nativeByComponent := map[string][]*basetypes.Node{}
	for _, n := range nodesByKindsOrAll(g, basetypes.KindType) {
		if n == nil || n.Meta == nil {
			continue
		}
		comp, _ := n.Meta["fabric_component"].(string)
		if comp == "" {
			continue
		}
		if _, isNative := n.Meta["fabric_native"]; isNative {
			nativeByComponent[fabricNormalize(comp)] = append(nativeByComponent[fabricNormalize(comp)], n)
		} else {
			specs = append(specs, n)
		}
	}
	if len(specs) == 0 || len(nativeByComponent) == 0 {
		return 0
	}

	var batch []*basetypes.Edge
	bound := 0
	for _, spec := range specs {
		comp, _ := spec.Meta["fabric_component"].(string)
		matches := nativeByComponent[fabricNormalize(comp)]
		if len(matches) == 0 {
			continue
		}
		linked := false
		for _, native := range matches {
			if native.ID == spec.ID {
				continue
			}
			batch = append(batch,
				fabricBridgeEdge(spec, native, comp),
				fabricBridgeEdge(native, spec, comp),
			)
			linked = true
		}
		if linked {
			bound++
		}
	}

	for _, e := range batch {
		g.AddEdge(e)
	}
	return bound
}

// fabricNormalize folds a component name for cross-language matching: the
// native side often carries platform prefixes/suffixes the JS spec drops
// (RCTWebView ↔ WebView). Lower-cases and strips a leading "rct"/"rn".
func fabricNormalize(name string) string {
	n := strings.ToLower(name)
	n = strings.TrimPrefix(n, "rct")
	n = strings.TrimPrefix(n, "rn")
	return n
}

func fabricBridgeEdge(from, to *basetypes.Node, component string) *basetypes.Edge {
	return &basetypes.Edge{
		From:            from.ID,
		To:              to.ID,
		Kind:            basetypes.EdgeReferences,
		SourceFile:      from.FilePath,
		Line:            from.StartLine,
		Confidence:      0.6,
		ConfidenceLabel: "",
		Origin:          basetypes.OriginASTInferred,
		Meta: map[string]any{
			basetypes.MetaVia:        fabricBridgeVia,
			"fabric_component":       component,
			"to_language":            to.Language,
			synth.MetaSynthesizedBy:  synth.SynthFabric,
			synth.MetaProvenance:     synth.ProvenanceHeuristic,
		},
	}
}
