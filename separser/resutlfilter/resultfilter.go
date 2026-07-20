// Package coverage 提供单文件解析结果的域开关过滤。
package resutlfilter

import "github.com/winezer0/parser/basetypes"

// defaultTodoTags 已移除：TODOs coverage 域已裁剪
// defaultTodoMaxText 已移除：TODOs coverage 域已裁剪

// Config 表示解析结果域过滤开关。
type Config struct {
	EnableFuncShape   bool
	EnableTypeShape   bool
	EnableConstants   bool
	EnableConcurrency bool
	EnablePubSub      bool
}

// Apply 根据配置对文件的 ExtractionResult 追加 Coverage 域节点/边，
// 或过滤掉未启用的 Coverage 域产生的节点/边。
//
// 调用时机：每个文件的 extractFile 成功返回后，在 applyRepoPrefix 之前。
// filePath 是相对于仓库根目录的正斜杠路径（未加前缀）。
func Apply(filePath string, cfg Config, result *basetypes.ExtractionResult) {
	if result == nil {
		return
	}

	// 注意：以下 Coverage 域已移除：
	// - todos（TODO/FIXME/HACK 注释追踪）
	// - licenses（SPDX 许可证检测）
	// - ownership（CODEOWNERS 团队所有权解析）

	// --- function_shape / type_shape / constants / concurrency ---
	// 这些域的节点/边由各语言 extractor 直接生成，Coverage 层仅在配置禁用时过滤掉它们。
	if !cfg.EnableFuncShape {
		stripFuncShapeArtifacts(result)
	}
	if !cfg.EnableTypeShape {
		stripTypeShapeArtifacts(result)
	}
	if !cfg.EnableConstants {
		stripConstantArtifacts(result)
	}
	if !cfg.EnableConcurrency {
		stripConcurrencyArtifacts(result)
	}

	// --- pubsub：KindTopic 和 KindEvent[pubsub] 节点由 extractor 生成，Coverage 层按需过滤 ---
	if !cfg.EnablePubSub {
		stripPubSubArtifacts(result)
	}
}

// stripFuncShapeArtifacts 过滤掉函数形参/泛型参数/闭包节点及其相关边。
// 当 EnableFuncShape=false 时调用。
func stripFuncShapeArtifacts(result *basetypes.ExtractionResult) {
	stripNodeKinds(result, map[basetypes.NodeKind]bool{
		basetypes.KindParam:        true,
		basetypes.KindGenericParam: true,
		basetypes.KindClosure:      true,
	})
}

// stripTypeShapeArtifacts 过滤掉类型别名/组合边（EdgeAliases/EdgeComposes）。
// 当 EnableTypeShape=false 时调用。
func stripTypeShapeArtifacts(result *basetypes.ExtractionResult) {
	keptEdges := result.Edges[:0]
	for _, e := range result.Edges {
		if e.Kind == basetypes.EdgeAliases || e.Kind == basetypes.EdgeComposes {
			continue
		}
		keptEdges = append(keptEdges, e)
	}
	result.Edges = keptEdges
}

// stripConstantArtifacts 过滤掉常量/枚举成员节点（KindConstant/KindEnumMember）。
// 当 EnableConstants=false 时调用。
func stripConstantArtifacts(result *basetypes.ExtractionResult) {
	stripNodeKinds(result, map[basetypes.NodeKind]bool{
		basetypes.KindConstant:   true,
		basetypes.KindEnumMember: true,
	})
}

// stripConcurrencyArtifacts 过滤掉并发边（EdgeSpawns/EdgeSends/EdgeRecvs）。
// 当 EnableConcurrency=false 时调用。
func stripConcurrencyArtifacts(result *basetypes.ExtractionResult) {
	keptEdges := result.Edges[:0]
	for _, e := range result.Edges {
		if e.Kind == basetypes.EdgeSpawns || e.Kind == basetypes.EdgeSends || e.Kind == basetypes.EdgeRecvs {
			continue
		}
		keptEdges = append(keptEdges, e)
	}
	result.Edges = keptEdges
}

// stripPubSubArtifacts 过滤掉消息队列主题/事件节点及相关边。
// 处理两类节点：
//   - KindTopic（topic::kafka::orders 等）
//   - KindEvent 中 Meta[basetypes.MetaEventKind]="pubsub" 的 pubsub 事件节点
//
// 同时清理相关的 EdgeEmits（目标是被过滤节点）和 EdgeListensOn 边。
// 当 EnablePubSub=false 时调用。
func stripPubSubArtifacts(result *basetypes.ExtractionResult) {
	// 收集需要过滤的节点 ID 集合
	stripped := make(map[string]struct{})
	keptNodes := result.Nodes[:0]
	for _, n := range result.Nodes {
		if n.Kind == basetypes.KindTopic || isPubsubEventNode(n) {
			stripped[n.ID] = struct{}{}
			continue
		}
		keptNodes = append(keptNodes, n)
	}
	result.Nodes = keptNodes

	if len(stripped) == 0 {
		return
	}

	// 过滤指向已删除节点的边，以及 EdgeListensOn 边
	keptEdges := result.Edges[:0]
	for _, e := range result.Edges {
		if e.Kind == basetypes.EdgeListensOn {
			continue
		}
		if e.Kind == basetypes.EdgeEmits {
			if _, ok := stripped[e.To]; ok {
				continue
			}
		}
		if _, ok := stripped[e.From]; ok {
			continue
		}
		if _, ok := stripped[e.To]; ok {
			continue
		}
		keptEdges = append(keptEdges, e)
	}
	result.Edges = keptEdges
}

// isPubsubEventNode 判断节点是否是 pubsub 域的 KindEvent 节点。
// pubsub 域与可观测性域（log/metric/trace）共用 KindEvent，通过 Meta[basetypes.MetaEventKind] 区分。
func isPubsubEventNode(n *basetypes.Node) bool {
	if n == nil || n.Kind != basetypes.KindEvent || n.Meta == nil {
		return false
	}
	kind, _ := n.Meta[basetypes.MetaEventKind].(string)
	return kind == "pubsub"
}

// stripNodeKinds 从 ExtractionResult 中过滤指定类型的节点及其相关边。
// 引用已删除节点（作为 From 或 To）的边也会一并删除，确保图不会出现悬空边。
func stripNodeKinds(result *basetypes.ExtractionResult, kinds map[basetypes.NodeKind]bool) {
	stripped := make(map[string]struct{})
	keptNodes := result.Nodes[:0]
	for _, n := range result.Nodes {
		if kinds[n.Kind] {
			stripped[n.ID] = struct{}{}
			continue
		}
		keptNodes = append(keptNodes, n)
	}
	result.Nodes = keptNodes

	if len(stripped) == 0 {
		return
	}

	keptEdges := result.Edges[:0]
	for _, e := range result.Edges {
		if _, ok := stripped[e.From]; ok {
			continue
		}
		if _, ok := stripped[e.To]; ok {
			// 指向已过滤节点的边：结构边应删除（悬空），引用边保留
			if isDanglingWhenTargetStripped(e.Kind) {
				continue
			}
		}
		keptEdges = append(keptEdges, e)
	}
	result.Edges = keptEdges
}

// isDanglingWhenTargetStripped 判断边在目标节点被过滤时是否应该被移除。
// 结构关系边（param_of / member_of / contains）指向被过滤节点时应删除（悬空）。
// 引用边（calls / references 等）在目标被过滤时保留，因为源端仍有意义。
func isDanglingWhenTargetStripped(kind basetypes.EdgeKind) bool {
	switch kind {
	case basetypes.EdgeParamOf, basetypes.EdgeMemberOf, basetypes.EdgeContains:
		return true // 结构边：目标被删除时该边悬空，应过滤
	}
	return false // 引用边：目标被删除时保留该边
}
