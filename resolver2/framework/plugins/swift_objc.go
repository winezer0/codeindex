package plugins

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver2/core"
	"github.com/winezer0/codeindex/resolver2/synth"
	"github.com/winezer0/parser/basetypes"
)

// swiftObjCBridgeVia marks a synthesized Swift↔ObjC bridge edge.
const swiftObjCBridgeVia = "swift.objc.bridge"

// SwiftObjCBridge 是 Swift ↔ Objective-C 桥的 framework-dispatch 合成器。
// Objective-C 抽取器按每个方法节点的规范 selector（`moveFrom:to:`、`viewDidLoad`）
// 命名；Swift 抽取器在每个 @objc 方法上打上该方法对外暴露的 ObjC selector
// （Meta["objc_selector"]），由参数标签或显式的 @objc(custom:) 覆盖推导而来。本
// pass 将二者连接：对每个 selector 匹配到 ObjC 方法节点的 Swift @objc 方法，它
// 合成一对 EdgeReferences 桥接边（每个方向一条），使导航与 find_usages 能跨越语言
// 边界——一个 ObjC selector 调用解析到 Swift 实现，一个 Swift 方法也展示其 ObjC
// 可见的对应方法。
//
// 全量重算且幂等：边从 selector metadata 重新推导，graph.AddEdge 按边键去重，且
// graph.EvictFile 在任一侧文件重建索引时双向丢弃该桥接。边运行在 ast_inferred
// 等级（selector 名匹配是启发式，而非类型校验的绑定），并携带完整 synthesizer
// 溯源。
var SwiftObjCBridge core.Resolver = core.NewNamedResolver(
	synth.SynthSwiftObjC,
	core.ResolverFunc(resolveSwiftObjCBridge),
)

// resolveSwiftObjCBridge runs the Swift↔ObjC bridge synthesis pass over g.
// 返回桥接到至少一个 ObjC selector 对应方法的 Swift 方法数量。
func resolveSwiftObjCBridge(g graph_store.Store) int {
	if g == nil {
		return 0
	}

	objcBySelector := map[string][]*basetypes.Node{}
	var swiftMethods []*basetypes.Node
	for _, n := range nodesByKindsOrAll(g, basetypes.KindMethod, basetypes.KindFunction) {
		if n == nil {
			continue
		}
		switch n.Language {
		case "objc":
			if n.Kind == basetypes.KindMethod && n.Name != "" {
				objcBySelector[n.Name] = append(objcBySelector[n.Name], n)
			}
		case "swift":
			if n.Meta != nil {
				if sel, _ := n.Meta["objc_selector"].(string); sel != "" {
					swiftMethods = append(swiftMethods, n)
				}
			}
		}
	}
	if len(objcBySelector) == 0 || len(swiftMethods) == 0 {
		return 0
	}

	var batch []*basetypes.Edge
	bridged := 0
	for _, sm := range swiftMethods {
		sel, _ := sm.Meta["objc_selector"].(string)
		matches := objcBySelector[sel]
		if len(matches) == 0 {
			continue
		}
		linked := false
		for _, om := range matches {
			if om.ID == sm.ID {
				continue
			}
			batch = append(batch,
				swiftObjCBridgeEdge(sm, om, sel),
				swiftObjCBridgeEdge(om, sm, sel),
			)
			linked = true
		}
		if linked {
			bridged++
		}
	}

	for _, e := range batch {
		g.AddEdge(e)
	}
	return bridged
}

// swiftObjCBridgeEdge builds one direction of the cross-language bridge.
func swiftObjCBridgeEdge(from, to *basetypes.Node, selector string) *basetypes.Edge {
	return &basetypes.Edge{
		From:       from.ID,
		To:         to.ID,
		Kind:       basetypes.EdgeReferences,
		SourceFile: from.FilePath,
		Line:       from.StartLine,
		Confidence: 0.6,
		Origin:     basetypes.OriginASTInferred,
		Meta: map[string]any{
			basetypes.MetaVia:       swiftObjCBridgeVia,
			"objc_selector":         selector,
			synth.MetaSynthesizedBy: synth.SynthSwiftObjC,
			synth.MetaProvenance:    synth.ProvenanceHeuristic,
			"bridge_from_lang":      from.Language,
			"bridge_to_lang":        to.Language,
		},
	}
}
