package zeroedge

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// ZeroEdgeClass 空关联边分类枚举
// 用于区分符号图查询结果为空的不同原因。
// 查询返回空存在两种完全不同的场景，上层程序原本无法直接区分；
// 若误判为“零引用、零使用”，会导致编辑前的安全校验机制失效。
type ZeroEdgeClass string

const (
	// ZeroEdgeNone 无空边异常
	// 该符号存在入调用、引用类关联边，查询结果正常，无需额外风险提示
	ZeroEdgeNone ZeroEdgeClass = "none"

	// ZeroEdgeLikelyUnused 大概率为未使用代码
	// 符号不存在任何入调用、入引用边，但存在其他结构类关联边；
	// 例如：文件定义关系、方法归属关系、自身向外调用/引用/类型关联等。
	// 该状态基本可判定为真实死代码：索引器已正常识别该符号，但没有任何地方调用它。
	ZeroEdgeLikelyUnused ZeroEdgeClass = "likely_unused"

	// ZeroEdgePossibleExtractionGap 疑似索引提取缺失
	// 该符号不存在任何类型的关联边。
	// 正常完成索引的函数、方法至少会存在一条结构边（文件定义、方法归属类型等）；
	// 全量边为空，大概率是提取器未处理该符号或对应文件，
	// 符号本身可能仍在正常使用，只是代码图暂无相关数据。
	// 该场景存在风险，不能贸然执行删除或重构操作。
	ZeroEdgePossibleExtractionGap ZeroEdgeClass = "possible_extraction_gap"
)

// ZeroEdgeCaveat 空图查询结果的结构化风险说明
// Class 为程序可识别的分类枚举，用于安全校验分支判断；
// Message 为简短可读文本，用于展示给用户查看
type ZeroEdgeCaveat struct {
	Class   ZeroEdgeClass `json:"class" toon:"class"`
	Message string        `json:"message" toon:"message"`
}

// ZeroImpactCaveat 空影响分析结果的单符号风险说明
// 针对批量符号做影响分析、结果为空时使用；
// 除分类与描述文本外，额外携带对应符号ID，用于定位具体目标
type ZeroImpactCaveat struct {
	ID      string        `json:"id" toon:"id"`
	Class   ZeroEdgeClass `json:"class" toon:"class"`
	Message string        `json:"message" toon:"message"`
}

// usageEdgeKinds 判定符号“被使用”的入边类型集合
// 包含调用、引用、类型实例化、继承实现、变量读写、测试关联等关系；
// 只要存在以上任意一类入边，即可判定该符号并非闲置死代码
var usageEdgeKinds = map[basetypes.EdgeKind]bool{
	basetypes.EdgeCalls:        true, // 被调用
	basetypes.EdgeReferences:   true, // 被引用
	basetypes.EdgeInstantiates: true, // 被实例化
	basetypes.EdgeImplements:   true, // 被实现
	basetypes.EdgeExtends:      true, // 被继承
	basetypes.EdgeReads:        true, // 变量被读取
	basetypes.EdgeWrites:       true, // 变量被写入
	basetypes.EdgeTests:        true, // 被测试代码关联
}

// UsageInboundEdgeKinds 获取标准“被使用”入边类型列表
// 该列表为 ClassifyZeroEdge 空边分类逻辑的统一判定依据；
// 对外暴露给节点度数聚合器等上层能力，保证服务端过滤规则完全一致。
// 数组顺序固定，可直接作为查询参数使用
func UsageInboundEdgeKinds() []basetypes.EdgeKind {
	return []basetypes.EdgeKind{
		basetypes.EdgeCalls,
		basetypes.EdgeReferences,
		basetypes.EdgeInstantiates,
		basetypes.EdgeImplements,
		basetypes.EdgeExtends,
		basetypes.EdgeReads,
		basetypes.EdgeWrites,
		basetypes.EdgeTests,
	}
}

// ClassifyZeroEdge 分析符号的所有入边、出边，判定查询结果为空的真实原因
// 用于解读「使用方、调用链、影响范围」查询返回空的三类场景：
//
//  1. ZeroEdgeNone：该符号存在至少一条有效使用类入边，代码正常被引用
//  2. ZeroEdgeLikelyUnused：无有效使用入边，但存在其他图边（结构归属边/自身向外的调用边等），
//     基本可判定为真实死代码
//  3. ZeroEdgePossibleExtractionGap：符号完全没有任何关联边，正常索引的代码必然存在基础结构边，
//     大概率是提取器漏扫该符号/文件，数据缺失
//
// 补充规则：
// 若传入未知符号ID、节点不存在，统一归类为索引提取缺失；
// 目标不在代码图中，和节点未完成关联绑定的风险等级一致，均不可贸然删改。
func ClassifyZeroEdge(ctx context.Context, g graph_store.Store, symbolID string) (ZeroEdgeClass, error) {
	if ctx == nil {
		return "", graph_store.ErrNilContext
	}
	if g == nil || symbolID == "" {
		return ZeroEdgePossibleExtractionGap, nil
	}
	node, err := graph_store.ReadNodeStrict(ctx, g, symbolID)
	if err != nil {
		return "", err
	}
	if node == nil {
		return ZeroEdgePossibleExtractionGap, nil
	}

	in, err := graph_store.ReadInEdgesStrict(ctx, g, symbolID)
	if err != nil {
		return "", err
	}
	out, err := graph_store.ReadOutEdgesStrict(ctx, g, symbolID)
	if err != nil {
		return "", err
	}

	if len(in) == 0 && len(out) == 0 {
		return ZeroEdgePossibleExtractionGap, nil
	}
	for _, e := range in {
		if usageEdgeKinds[e.Kind] {
			return ZeroEdgeNone, nil
		}
	}
	return ZeroEdgeLikelyUnused, nil
}

// zeroEdgeMessagesMessages 将每个分类映射到其可读的人类文本说明。
var zeroEdgeMessages = map[ZeroEdgeClass]string{
	ZeroEdgeLikelyUnused: "no incoming call or reference edges, but the symbol is " +
		"indexed (it has structural or outgoing edges) — consistent with genuine " +
		"unused code that is safe to remove.",
	ZeroEdgePossibleExtractionGap: "the symbol has no graph edges of any kind. A " +
		"normally indexed symbol always has at least a structural edge, so the " +
		"extractor most likely did not process it — treat this empty result as " +
		"unverified, not as proof the symbol is unused.",
}

// zeroEdgeNotFoundMessage 是当查询的 ID 不存在于图中时的提示文本
// 这几乎总是由于输入错误或缺少仓库前缀所致，而非真正的提取缺失。
const zeroEdgeNotFoundMessage = "no symbol with this id is in the graph — the id is " +
	"probably mistyped or missing its repo prefix (ids look like " +
	"<repo>/<path>::<symbol>, e.g. gortex/internal/x.go::Foo). Run a symbol search to " +
	"get the exact id; treat this empty result as unverified, not as proof of no usages."

// CaveatForZeroEdge 用于构建空图查询结果中 symbolID 的结构化警告信息。当
// 符号存在入边使用边（ZeroEdgeNone）时，该函数返回 nil
// 非空结果不包含任何警告信息，因此调用者可以无条件地将返回值附加。
func CaveatForZeroEdge(ctx context.Context, g graph_store.Store, symbolID string) (*ZeroEdgeCaveat, error) {
	if ctx == nil {
		return nil, graph_store.ErrNilContext
	}
	// 目标节点根本不存在于代码图中，是查询结果显示“零处引用”最常见的意外原因；
	// 一般由节点ID书写错误、或是缺失仓库前缀导致。
	// 此处仍归类为索引数据缺失（extraction-gap），保证安全校验机制正常触发；
	// 但提示文案将问题指向**节点ID本身**，而非索引提取器。
	if g != nil && symbolID != "" {
		node, err := graph_store.ReadNodeStrict(ctx, g, symbolID)
		if err != nil {
			return nil, err
		}
		if node == nil {
			return &ZeroEdgeCaveat{Class: ZeroEdgePossibleExtractionGap, Message: zeroEdgeNotFoundMessage}, nil
		}
	}
	class, err := ClassifyZeroEdge(ctx, g, symbolID)
	if err != nil {
		return nil, err
	}
	if class == ZeroEdgeNone {
		return nil, nil
	}
	return &ZeroEdgeCaveat{Class: class, Message: zeroEdgeMessages[class]}, nil
}
