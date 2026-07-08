package resolver

import (
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/parser/basetypes"
)

// fabricBridgeVia marks a synthesized Fabric spec↔native-view-manager edge.
const fabricBridgeVia = "fabric.component"

// ResolveFabricComponents 是 React Native Fabric / Codegen 视图组件的
// framework-dispatch 合成器。TS 抽取器为每个 `codegenNativeComponent<Props>('Name')`
// spec 发出一个节点（Meta fabric_component，外加来自 DirectEventHandler props 的
// fabric_events）；Objective-C 和 Java 抽取器为每个原生视图管理器发出一个节点
// （fabric_component 由管理器类名推导，外加 fabric_props）。本 pass 按组件名将
// spec 与其原生实现绑定，使用双向 EdgeReferences 桥接边，使 Fabric 组件 spec
// 解析到渲染它的原生代码。
//
// 全量重算且幂等（graph.AddEdge 去重；graph.EvictFile 在重建索引时丢弃该桥接）。
// 边运行在 ast_inferred 等级，并携带 synthesizer 溯源。
//
// 返回绑定到至少一个原生视图管理器的 Fabric spec 数量。
func ResolveFabricComponents(g graph_store.Store) int {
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
		FilePath:        from.FilePath,
		Line:            from.StartLine,
		Confidence:      0.6,
		ConfidenceLabel: basetypes.ConfidenceLabelFor(basetypes.EdgeReferences, 0.6),
		Origin:          basetypes.OriginASTInferred,
		Meta: map[string]any{
			"via":              fabricBridgeVia,
			"fabric_component": component,
			"to_language":      to.Language,
			MetaSynthesizedBy:  SynthFabric,
			MetaProvenance:     ProvenanceHeuristic,
		},
	}
}
