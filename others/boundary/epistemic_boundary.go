package boundary

import (
	"context"
	"sort"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/parser/basetypes"
)

// EpistemicBoundary 认知边界节点
// 用于标记一处**未解析/动态派发**位置；出现该边界时，代码遍历统计结果仅为**数量下限**，而非精确值。
// 它回答一个关键问题：“真实影响范围、可达集合是否比统计结果更大？”
// 答案为：是。因为解析器无法绑定该引用，背后隐藏了数量未知的调用方/被调用方。
//
// 该对象属于**遍历过程的附加属性**，不会新增节点类型、关系边类型。
// 标记范围：
// 1. 遍历过程中被静默丢弃的边（指向 UNRS::* 未解析目标的出边）
// 2. 结构上存在动态派发的场景（实现接口的节点，可能通过接口间接调用）
type EpistemicBoundary struct {
	SeedID    string         `json:"seed_id"`             // 起始分析节点 ID
	SeedName  string         `json:"seed_name,omitempty"` // 起始节点名称（可选）
	Target    string         `json:"target,omitempty"`    // 边界指向的目标节点/名称（可选）
	EdgeKind  string         `json:"edge_kind,omitempty"` // 关系边类型（可选）
	Reason    BoundaryReason `json:"reason"`              // 边界产生原因分类
	Direction string         `json:"direction"`           // 方向：callers（调用方）、callees（被调用方）
}

// BoundaryReason 边界原因枚举
// 用于区分为何当前统计结果仅为下限值。
// 分类规则与解析结果、动态派发体系对齐，仅依赖图结构判断，无需名称解析
type BoundaryReason string

const (

	// BoundaryDynamicDispatch 动态派发边界
	// 节点存在向外的调用/引用边，且目标被解析器标记为 `UNRS::*` 未解析占位；
	// 实际被调用的对象集合可能比当前统计结果更多
	BoundaryDynamicDispatch BoundaryReason = "dynamic_dispatch"

	// BoundaryInterfaceDispatch 接口派发边界
	// 当前节点实现或重写了接口方法，调用方可能通过接口发起调用；
	// 这类通过接口转发的调用不会直接关联到当前节点，因此实际调用方集合可能更大
	BoundaryInterfaceDispatch BoundaryReason = "interface_dispatch"
	// BoundaryExternal 外部代码边界
	// 关联边指向 `ext::` 外部命名空间，代码调用链路已离开当前索引的代码库。
	// 仅做透明展示，**不会让统计结果变为下限值**
	BoundaryExternal BoundaryReason = "external_boundary"
	// BoundaryStub 存根节点边界
	// 关联边指向 stdlib（标准库）、builtin（语言内置）、module（外部模块）类型存根节点。
	// 仅做信息展示，不会使统计结果变为下限值；外部标准库调用不会在当前仓库内产生额外调用/被调用关系
	BoundaryStub BoundaryReason = "stub"
)

// maxBoundaries 单条结果的边界列表最大条数限制
// 防止出现极端中心节点导致返回数据体量膨胀，该规则与 impact.go 中的 maxPerTier 保持一致
const maxBoundaries = 50

// ClassifyDroppedTarget 对遍历链路中无法继续追踪的边目标进行分类
// 返回值：(边界原因, 是否为截断边界)
// ok=false 代表目标是代码图内普通节点，可正常向下遍历
func ClassifyDroppedTarget(targetID, source string, kind basetypes.EdgeKind) (BoundaryReason, bool) {
	// 优先检查外部来源（标准库/外部依赖），即使目标同时带有 UNRS:: 前缀。
	// 外部基础库节点（KindFunction + Source=std）同时带有 NODE:: 前缀，
	// 必须先检查 IsExternalSource 以确保标准库存根被正确归类为 Stub 而非 DynamicDispatch。
	if basetypes.IsExternalSource(source) {
		return BoundaryStub, true
	}
	if repoutils.IsUnresolvedTarget(targetID) {
		return BoundaryDynamicDispatch, true
	}
	toNode := basetypes.ParseToNode(targetID)
	if basetypes.IsKnownExternal(source) || toNode.Ecosys != "" {
		return BoundaryExternal, true
	}
	return "", false
}

// CalleeBoundaries 扫描指定节点的所有出边，识别正向（被调用方方向）遍历无法继续追踪的调用/引用目标
// 每一处此类边界，都说明实际可到达的被调用方集合，可能大于当前统计结果
func CalleeBoundaries(ctx context.Context, g graph_store.Store, nodeIDs []string, limit int) ([]EpistemicBoundary, error) {
	if ctx == nil {
		return nil, graph_store.ErrNilContext
	}
	if g == nil {
		return nil, nil
	}
	if limit <= 0 {
		limit = maxBoundaries
	}
	seen := map[string]bool{}
	var out []EpistemicBoundary
	for _, id := range nodeIDs {
		edges, err := graph_store.ReadOutEdgesStrict(ctx, g, id)
		if err != nil {
			return nil, err
		}
		for _, e := range edges {
			if e.Kind != basetypes.EdgeCalls && e.Kind != basetypes.EdgeReferences {
				continue
			}
			reason, ok := ClassifyDroppedTarget(e.To, e.Source, e.Kind)
			if !ok {
				continue
			}
			key := id + "\x00" + e.To
			if seen[key] {
				continue
			}
			seen[key] = true
			seedName, err := nameForID(ctx, g, id)
			if err != nil {
				return nil, err
			}
			out = append(out, EpistemicBoundary{
				SeedID:    id,
				SeedName:  seedName,
				Target:    boundaryTargetName(e.To),
				EdgeKind:  string(e.Kind),
				Reason:    reason,
				Direction: "callees",
			})
			if len(out) >= limit {
				return sortBoundaries(out), nil
			}
		}
	}
	return sortBoundaries(out), nil
}

// CallerBoundaries 标记调用方统计结果仅为下限值的节点
// 原理：若节点实现或重写了接口方法，从结构上就存在接口动态派发调用的可能；
// 外部调用方可通过接口间接访问该节点，这部分调用不会直接归属到当前节点，导致统计不全。
// 函数会记录对应的接口信息，方便后续进一步查询接口实现、接口调用方，补全完整调用链路
func CallerBoundaries(ctx context.Context, g graph_store.Store, nodeIDs []string, limit int) ([]EpistemicBoundary, error) {
	if ctx == nil {
		return nil, graph_store.ErrNilContext
	}
	if g == nil {
		return nil, nil
	}
	if limit <= 0 {
		limit = maxBoundaries
	}
	seen := map[string]bool{}
	var out []EpistemicBoundary
	for _, id := range nodeIDs {
		edges, err := graph_store.ReadOutEdgesStrict(ctx, g, id)
		if err != nil {
			return nil, err
		}
		for _, e := range edges {
			if e.Kind != basetypes.EdgeImplements && e.Kind != basetypes.EdgeOverrides {
				continue
			}
			key := id + "\x00" + e.To
			if seen[key] {
				continue
			}
			seen[key] = true
			seedName, err := nameForID(ctx, g, id)
			if err != nil {
				return nil, err
			}
			out = append(out, EpistemicBoundary{
				SeedID:    id,
				SeedName:  seedName,
				Target:    boundaryTargetName(e.To),
				EdgeKind:  string(e.Kind),
				Reason:    BoundaryInterfaceDispatch,
				Direction: "callers",
			})
			if len(out) >= limit {
				return sortBoundaries(out), nil
			}
		}
	}
	return sortBoundaries(out), nil
}

// LowerBoundCaveat 判断当前边界集合是否导致统计结果仅为真实数量的下限
// 仅动态派发、接口派发两类边界会触发该判定；
// external 外部节点、stdlib/stub存根节点仅做展示，不存在仓库内隐藏的调用/被调用关系，不触发标记。
// 该设计用于防范过度告警：避免几乎所有调用标准库的符号都被误判为统计结果不全
func LowerBoundCaveat(boundaries []EpistemicBoundary) bool {
	for _, b := range boundaries {
		if b.Reason == BoundaryDynamicDispatch || b.Reason == BoundaryInterfaceDispatch {
			return true
		}
	}
	return false
}

// boundaryTargetName 格式化边界目标展示名称
// 若是未解析目标ID，只提取原始符号名；普通ID直接原样返回
func boundaryTargetName(id string) string {
	if repoutils.IsUnresolvedTarget(id) {
		return repoutils.UnresolvedName(id)
	}
	return id
}

// nameForID 根据节点ID获取节点名称
// 节点不存在则返回空字符串
func nameForID(ctx context.Context, g graph_store.Store, id string) (string, error) {
	n, err := graph_store.ReadNodeStrict(ctx, g, id)
	if err != nil {
		return "", err
	}
	if n != nil {
		return n.Name, nil
	}
	return "", nil
}

// sortBoundaries 对边界列表进行稳定排序
// 排序规则：优先按起始节点ID升序，ID相同时再按目标ID升序
func sortBoundaries(bs []EpistemicBoundary) []EpistemicBoundary {
	sort.SliceStable(bs, func(i, j int) bool {
		if bs[i].SeedID != bs[j].SeedID {
			return bs[i].SeedID < bs[j].SeedID
		}
		return bs[i].Target < bs[j].Target
	})
	return bs
}
