package dataflow

import (
	"context"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	cfg2 "github.com/winezer0/codeindex/others/dataflow/cfg"
	"github.com/winezer0/parser/basetypes"
)

// EdgeStep.Refined 字段标注常量，用于CFG精细化分析结果标记
// confirmed_intraprocedural：同函数内存在合法到达定值链，该值传递跳转真实有效
// pruned：所有执行路径上，源头变量定义在抵达目标前都会被覆盖，跳转实际不可达
const (
	RefinedConfirmed = "confirmed_intraprocedural"
	RefinedPruned    = "pruned"
)

// prunedPenalty 存在无效跳转时，路径置信度缩放系数；不会直接丢弃路径，仅降低排序优先级
const prunedPenalty = 0.25

// defaultRefinerCapacity 单个精细化器缓存函数CFG最大容量
// 污点批量查询会复用同一个精细化器处理多组源汇对，缓存需容纳单轮查询所有路径涉及的全部函数
// 容量按默认最大路径数×单路径最大跳数计算，减少FIFO缓存频繁淘汰重建开销；查询结束后精细化器整体释放，控制瞬时内存占用
const defaultRefinerCapacity = DefaultMaxPaths * DefaultMaxDepth

// FuncSource 单个函数源码片段，附带源码首行在完整文件中的绝对行号
type FuncSource struct {
	Src       []byte
	StartLine int
}

// SourceResolver 函数源码读取回调接口
// MCP层实现支持编辑器未保存缓冲读取；单元测试可直接返回内存预置源码
type SourceResolver func(fn *basetypes.Node) (FuncSource, error)

// Refiner 数据流路径精细化分析器
// 仅对EdgeValueFlow边做校验：若跳转两端绑定变量属于同一个函数，则基于CFG到达定值链判断链路有效性
// 函数CFG延迟构建，仅缓存查询路径实际用到的函数；采用FIFO淘汰策略
// 非并发安全，单次查询独立实例化
type Refiner struct {
	g       graph_store.Store
	resolve SourceResolver
	cap     int                  // 缓存最大容量
	entries map[string]*refEntry // 函数ID → CFG与到达定值结果缓存
	order   []string             // FIFO淘汰顺序队列
}

// refEntry 单函数缓存条目
// c=nil代表负缓存：语言不支持、源码读取失败、语法解析出错，后续不再重复解析
type refEntry struct {
	c *cfg2.CFG
	r *cfg2.ReachingResult
}

// NewRefiner 新建精细化器，绑定图存储与源码读取器；capacity≤0自动使用默认容量
func NewRefiner(g graph_store.Store, resolve SourceResolver, capacity int) *Refiner {
	if capacity <= 0 {
		capacity = defaultRefinerCapacity
	}
	return &Refiner{
		g:       g,
		resolve: resolve,
		cap:     capacity,
		entries: make(map[string]*refEntry, capacity),
	}
}

// refinePaths 批量标记路径内value_flow跳转的精细化状态，存在pruned跳转则衰减路径置信分
// 返回true代表至少一条路径置信度发生变化，上层需要重新排序路径
func (r *Refiner) refinePathsContext(ctx context.Context, paths []Path) (bool, error) {
	if r == nil {
		return false, nil
	}
	if ctx == nil {
		return false, graph_store.ErrNilContext
	}
	changed := false
	for pi := range paths {
		for si := range paths[pi].Edges {
			step := &paths[pi].Edges[si]
			if basetypes.EdgeKind(step.Kind) != basetypes.EdgeValueFlow {
				continue
			}
			refined, err := r.refineStepContext(ctx, step)
			if err != nil {
				return changed, err
			}
			switch refined {
			case RefinedConfirmed:
				step.Refined = RefinedConfirmed
			case RefinedPruned:
				step.Refined = RefinedPruned
				paths[pi].Confidence *= prunedPenalty
				changed = true
			}
		}
	}
	return changed, nil
}

// refineStep 校验单条数据流跳转，返回精细化标记；返回空字符串代表超出校验范围：
// 两端变量不属于同一函数、语言不支持CFG分析、无法定位两端变量对应的CFG语句
func (r *Refiner) refineStepContext(ctx context.Context, step *EdgeStep) (string, error) {
	fromOwner, fromName, ok := splitBindingID(step.From)
	if !ok {
		return "", nil
	}
	toOwner, toName, ok := splitBindingID(step.To)
	if !ok || fromName == "" || toName == "" {
		return "", nil
	}
	// 统一格式下 owner 为空，通过 EdgeMemberOf 查找所有者
	if fromOwner == "" {
		var err error
		fromOwner, err = ownerByEdgeMemberOf(ctx, r.g, step.From)
		if err != nil {
			return "", err
		}
	}
	if toOwner == "" {
		var err error
		toOwner, err = ownerByEdgeMemberOf(ctx, r.g, step.To)
		if err != nil {
			return "", err
		}
	}
	if fromOwner == "" || toOwner == "" || fromOwner != toOwner {
		return "", nil
	}
	ent, err := r.entryFor(ctx, fromOwner)
	if err != nil {
		return "", err
	}
	if ent == nil || ent.c == nil {
		return "", nil
	}

	defStmt, err := r.bindingDefStmt(ctx, ent, step.From, fromName)
	if err != nil {
		return "", err
	}
	if defStmt == nil {
		return "", nil
	}
	toNode, err := graph_store.ReadNodeStrict(ctx, r.g, step.To)
	if err != nil {
		return "", err
	}
	if toNode == nil || toNode.StartLine == 0 {
		return "", nil
	}
	useStmt := ent.c.StatementAt(toNode.StartLine, toName)
	if useStmt == nil || useStmt.Index == defStmt.Index {
		return "", nil
	}
	// The hop claims `toName`'s definition consumes `fromName`. If
	// the CFG statement doesn't even read fromName the extraction
	// disagrees with the graph edge — stay unmarked rather than
	// judging on mismatched evidence.
	reads := false
	for _, u := range useStmt.Uses {
		if u == fromName {
			reads = true
			break
		}
	}
	if !reads {
		return "", nil
	}
	for _, ch := range ent.r.ChainsFor(useStmt.Index) {
		if ch.Var != fromName {
			continue
		}
		for _, d := range ch.Defs {
			if d == defStmt.Index {
				return RefinedConfirmed, nil
			}
		}
	}
	// fromName is read at the target statement, but the specific
	// definition this hop starts from never reaches it — every path
	// kills it first.
	return RefinedPruned, nil
}

// bindingDefStmt 根据绑定节点ID定位其定义语句：
// 参数变量匹配CFG入口块合成param语句；局部变量匹配覆盖该绑定行的定义语句
func (r *Refiner) bindingDefStmt(ctx context.Context, ent *refEntry, id, name string) (*cfg2.Statement, error) {
	// 统一格式：解析 ToNode 判断 KindParam
	tn := basetypes.ParseUnifiedNodeID(id)
	isParam := tn.NodeKind == basetypes.KindParam
	if isParam {
		for _, st := range ent.c.Stmts {
			if st.Kind != "param" {
				continue
			}
			for _, d := range st.Defs {
				if d == name {
					return st, nil
				}
			}
		}
		return nil, nil
	}
	node, err := graph_store.ReadNodeStrict(ctx, r.g, id)
	if err != nil {
		return nil, err
	}
	if node == nil || node.StartLine == 0 {
		return nil, nil
	}
	return ent.c.StatementAt(node.StartLine, name), nil
}

// entryFor 获取函数缓存条目，不存在则首次解析构建CFG与到达定值结果，失败写入负缓存避免重复重试
func (r *Refiner) entryFor(ctx context.Context, ownerID string) (*refEntry, error) {
	if ent, ok := r.entries[ownerID]; ok {
		return ent, nil
	}
	ent := &refEntry{}
	r.insert(ownerID, ent)

	fn, err := graph_store.ReadNodeStrict(ctx, r.g, ownerID)
	if err != nil {
		return ent, err
	}
	if fn == nil || (fn.Kind != basetypes.KindFunction && fn.Kind != basetypes.KindMethod) {
		return ent, nil
	}
	if !cfg2.SupportedLanguage(fn.Language) || fn.StartLine == 0 || fn.EndLine == 0 {
		return ent, nil
	}
	src, err := r.resolve(fn)
	if err != nil || len(src.Src) == 0 {
		return ent, nil
	}
	c, err := cfg2.Build(src.Src, fn.Language, cfg2.Options{
		LineOffset: src.StartLine - 1,
		FuncName:   fn.Name,
	})
	if err != nil {
		return ent, nil
	}
	ent.c = c
	ent.r = c.ReachingDefinitions()
	return ent, nil
}

// insert 写入缓存，超出容量淘汰最早访问的函数条目
func (r *Refiner) insert(key string, ent *refEntry) {
	if len(r.order) >= r.cap {
		oldest := r.order[0]
		r.order = r.order[1:]
		delete(r.entries, oldest)
	}
	r.entries[key] = ent
	r.order = append(r.order, key)
}

// ownerByEdgeMemberOf 通过 EdgeMemberOf 边查找节点所属函数。
func ownerByEdgeMemberOf(ctx context.Context, g graph_store.ContextReader, id string) (string, error) {
	edges, err := g.GetOutEdgesContext(ctx, id)
	if err != nil {
		return "", err
	}
	for _, e := range edges {
		if e.Kind == basetypes.EdgeMemberOf || e.Kind == basetypes.EdgeParamOf {
			return e.To, nil
		}
	}
	return "", nil
}

// splitBindingID 从绑定节点ID中提取变量名。
// 统一格式 `UNRS::[local]::[name]::...` 或 `UNRS::[param]::[name]::...` 直接取 Name；
// 旧格式 `owner#local:name` 仍兼容存量数据。
// 返回值 owner 仅对旧格式有效（嵌入在 ID 中），统一格式下需通过 GetOutEdges 查找。
func splitBindingID(id string) (owner, name string, ok bool) {
	tn := basetypes.ParseUnifiedNodeID(id)
	if tn.NodeKind == basetypes.KindLocal || tn.NodeKind == basetypes.KindParam {
		return "", tn.Name, true
	}
	// 旧格式兼容
	if i := strings.Index(id, "#local:"); i > 0 {
		return id[:i], trimBindingSuffix(id[i+len("#local:"):]), true
	}
	if i := strings.Index(id, "#param:"); i > 0 {
		return id[:i], trimBindingSuffix(id[i+len("#param:"):]), true
	}
	return "", "", false
}

// trimBindingSuffix 剔除绑定ID变量名后的@位置/偏移后缀，提取纯净变量名用于CFG匹配
func trimBindingSuffix(rest string) string {
	if j := strings.IndexByte(rest, '@'); j >= 0 {
		return rest[:j]
	}
	return rest
}
