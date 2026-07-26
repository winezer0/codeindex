// Package dataflow 实现轻量CPG数据流底层能力，对外提供flow_between、taint_paths两类MCP工具查询
// 遍历图中 EdgeValueFlow / EdgeArgOf / EdgeReturnsTo 三类数据流边，支撑Agent两类核心查询场景：
//
//  1. flow_between(source_id, sink_id, max_depth) — 枚举连接两个指定符号的所有加权可达路径
//     适用场景：重构安全性校验（修改函数返回值，找出所有最终消费该返回值的调用位点）、漏洞溯源（追踪异常数值源头）
//
//  2. taint_paths(source_pattern, sink_pattern) — 通过匹配表达式批量解析源头/汇点集合，再对每一组源-汇对执行flow_between
//     适用场景：安全污点分析（从环境变量读取流向数据库查询的全链路）、架构审计（请求体数据流向日志打印点位）
//
// 遍历范围：仅实现 Joern CPG可达性能力的最小可用子集
// - 过程内数据依赖：索引阶段预生成 EdgeValueFlow 边
// - 过程间函数绑定：每个调用点生成 EdgeArgOf（实参→形参）、EdgeReturnsTo（被调用返回→赋值变量）
//
// 遍历方向说明：flow_between 固定正向遍历（沿节点出边），所有数据流边均按数值传递方向构建：
// value_flow：源头 → 使用者
// arg_of：实参 → 被调用函数形参
// returns_to：被调用返回值 → 接收赋值变量
// BFS正向遍历可回答「该数值会流向哪些位置」；反向溯源（数值来自哪里）为后续迭代规划能力，当前版本可交换源、汇节点实现近似反向查询。
package dataflow

import (
	"sort"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// DefaultMaxDepth BFS遍历默认最大深度，单条数据流边计一跳
// 经验值8层覆盖绝大多数业务处理逻辑、安全污点链路；同时避免完全连通大图导致返回结果膨胀
const DefaultMaxDepth = 8

// DefaultMaxPaths 单组源-汇最多返回独立路径数量
// 结果会按优先级排序：CFG精细化验证通过路径 > 被裁剪无效路径；同验证状态下按路径长度、边置信度排序，优先展示可信度最高链路
const DefaultMaxPaths = 10

// EdgeStep 单条数据流路径上的一步跳转，存储边类型、来源分层、分层标签
// 上层调用无需重复计算来源与分层映射；若跳转两端属于同一函数，会通过CFG到达定值分析打上精细化标记：
// confirmed_intraprocedural：同函数内存在合法def→use定值使用链，链路真实有效
// pruned：该跳转源头变量定义在抵达目标前已被全部覆盖，路径不可达
// 跨函数跳转无精细化标记，Refined字段留空
type EdgeStep struct {
	From    string `json:"from"`
	To      string `json:"to"`
	Kind    string `json:"kind"`
	Origin  string `json:"origin,omitempty"`
	Tier    string `json:"tier,omitempty"`
	Refined string `json:"refined,omitempty"`
}

// Path 从源头节点到汇点节点有序跳转序列
// IDs：节点ID序列（源头在前，长度比Edges多1）
// Confidence：0~1归一化置信分，由每条边来源分层加权计算，分值越高链路可信度越强
type Path struct {
	IDs        []string   `json:"ids"`
	Edges      []EdgeStep `json:"edges"`
	Confidence float64    `json:"confidence"`
}

// Length 返回路径总跳数
func (p Path) Length() int { return len(p.Edges) }

// Engine 数据流查询执行器，持有图存储引用，对外暴露两套MCP标准查询接口
// 仅依赖graph_store读接口，原生并发安全；若挂载Refiner精细化器则非并发安全（精细化器缓存单函数CFG，仅单次查询复用）
type Engine struct {
	g       graph_store.Reader
	refiner *Refiner
}

// New 创建绑定指定图存储的数据流引擎
func New(g graph_store.Reader) *Engine { return &Engine{g: g} }

// WithRefiner 挂载基于CFG到达定值的精细化分析器
// FlowBetween / TaintPaths 结果中，同函数value_flow跳转将携带 confirmed_intraprocedural / pruned 标记
// 返回引擎对象支持链式调用
func (e *Engine) WithRefiner(r *Refiner) *Engine {
	e.refiner = r
	return e
}

// IsDataflowKind 判断边类型是否为数据流遍历三类目标边之一
func IsDataflowKind(k basetypes.EdgeKind) bool {
	switch k {
	case basetypes.EdgeValueFlow, basetypes.EdgeArgOf, basetypes.EdgeReturnsTo:
		return true
	}
	return false
}

// FlowBetween 正向BFS查询源节点到汇节点的最短数据流路径，最多返回maxPaths条；超过maxDepth无可达路径返回nil
// maxDepth/maxPaths传0自动填充默认安全阈值
func (e *Engine) FlowBetween(sourceID, sinkID string, maxDepth, maxPaths int) []Path {
	return e.FlowBetweenWithTier(sourceID, sinkID, maxDepth, maxPaths, "")
}

// FlowBetweenWithTier 带来源分层过滤的flow_between扩展接口
// 遍历阶段跳过Origin分层低于minTier的边，提前剪枝不可能生成完整高可信度链路的分支；
// minTier传空等价原生FlowBetween，不启用分层过滤；每条保留边会携带分层标签供上层直接读取
func (e *Engine) FlowBetweenWithTier(sourceID, sinkID string, maxDepth, maxPaths int, minTier string) []Path {
	if e == nil || e.g == nil || sourceID == "" || sinkID == "" {
		return nil
	}
	if sourceID == sinkID {
		return []Path{{IDs: []string{sourceID}, Confidence: 1}}
	}
	if maxDepth <= 0 {
		maxDepth = DefaultMaxDepth
	}
	if maxPaths <= 0 {
		maxPaths = DefaultMaxPaths
	}

	// DFS with depth bound. We track the current path's node set
	// to prevent cycles. Memoisation by (node, depth) would help
	// pathological graphs but the maxDepth cap is already
	// effective on real codebases — the typical taint walk hits
	// 4-6 hops before either landing on the sink or running out
	// of frontier.
	var paths []Path
	visited := make(map[string]bool, 32)
	stack := []string{sourceID}
	steps := []EdgeStep{}
	visited[sourceID] = true

	var dfs func(nodeID string, depth int)
	dfs = func(nodeID string, depth int) {
		if len(paths) >= maxPaths {
			return
		}
		if depth >= maxDepth {
			return
		}
		out := e.g.GetOutEdges(nodeID)
		for _, ed := range out {
			if !IsDataflowKind(ed.Kind) {
				continue
			}
			if visited[ed.To] {
				continue
			}
			origin := edgeOrigin(ed)
			if minTier != "" && !basetypes.MeetsMinTier(origin, minTier) {
				continue
			}
			step := EdgeStep{
				From:   ed.From,
				To:     ed.To,
				Kind:   string(ed.Kind),
				Origin: origin,
				Tier:   basetypes.OriginToTier(origin),
			}
			if ed.To == sinkID {
				ids := append([]string(nil), stack...)
				ids = append(ids, ed.To)
				edgeCopy := append([]EdgeStep(nil), steps...)
				edgeCopy = append(edgeCopy, step)
				paths = append(paths, Path{
					IDs:        ids,
					Edges:      edgeCopy,
					Confidence: confidenceFromEdges(edgeCopy),
				})
				if len(paths) >= maxPaths {
					return
				}
				continue
			}
			visited[ed.To] = true
			stack = append(stack, ed.To)
			steps = append(steps, step)
			dfs(ed.To, depth+1)
			stack = stack[:len(stack)-1]
			steps = steps[:len(steps)-1]
			delete(visited, ed.To)
		}
	}
	dfs(sourceID, 0)

	// CFG-backed refinement: judge same-function value_flow hops
	// with reaching-definition chains before ranking, so pruned
	// paths sink below confirmed ones.
	if e.refiner != nil {
		e.refiner.refinePaths(paths)
	}

	rankPaths(paths)
	if len(paths) > maxPaths {
		paths = paths[:maxPaths]
	}
	return paths
}

// edgeOrigin 读取边Origin来源标识；兼容旧版无Origin字段图数据，通过元数据自动推算默认来源分层
func edgeOrigin(e *basetypes.Edge) string {
	if e.Origin != "" {
		return e.Origin
	}
	src, _ := e.Meta[basetypes.MetaSemanticSource].(string)
	return basetypes.OriginTierByEdge(e.Kind, e.Confidence, src)
}

// rankPaths 原地排序路径，优先级规则：
// 1. 无pruned无效跳转的合法路径 > 存在无效跳转路径
// 2. 同验证状态下，跳数越少越靠前
// 3. 跳数相同时，整体置信度越高越靠前
func rankPaths(paths []Path) {
	sort.SliceStable(paths, func(i, j int) bool {
		pi, pj := hasPrunedHop(paths[i]), hasPrunedHop(paths[j])
		if pi != pj {
			return !pi // non-pruned paths rank ahead of pruned ones
		}
		if len(paths[i].Edges) != len(paths[j].Edges) {
			return len(paths[i].Edges) < len(paths[j].Edges)
		}
		return paths[i].Confidence > paths[j].Confidence
	})
}

// hasPrunedHop 判断路径中是否存在被CFG分析裁剪、实际不可达的跳转
func hasPrunedHop(p Path) bool {
	for _, e := range p.Edges {
		if e.Refined == RefinedPruned {
			return true
		}
	}
	return false
}

// confidenceFromEdges 由路径所有边分层计算整体归一化置信分（几何平均）
// 单条弱可信度边会大幅拉低整条链路得分，贴合直觉：整条链路可信度由最弱一环决定
func confidenceFromEdges(edges []EdgeStep) float64 {
	if len(edges) == 0 {
		return 1
	}
	prod := 1.0
	for _, e := range edges {
		prod *= confidenceFromOrigin(e.Origin, e.Kind)
	}
	return prod
}

// confidenceFromOrigin 单条边分层→置信分映射，复用底层basetypes统一权重规则，保证数据流/调用路径置信度计算标准一致
func confidenceFromOrigin(origin, kind string) float64 {
	// Delegates to the shared basetypes.EdgeTierScore so dataflow and callpath
	// compute path confidence from one provenance→weight mapping.
	return basetypes.EdgeTierScore(origin, basetypes.EdgeKind(kind))
}

// ResolveCandidates 遍历图，返回最多limit个匹配表达式的符号节点，直接携带节点完整信息避免二次查询
// 仅遍历污点分析允许的8类节点，不扫描文件、包、导入等无数值语义节点，减少IO开销；匹配后置过滤在内存执行
func (e *Engine) ResolveCandidates(p TaintPattern, limit int) []*basetypes.Node {
	if e == nil || e.g == nil || p.Empty() {
		return nil
	}
	if limit <= 0 {
		limit = 100
	}
	out := make([]*basetypes.Node, 0, 16)
	for _, k := range taintEligibleKinds {
		if len(out) >= limit {
			break
		}
		for n := range e.g.NodesByKind(k) {
			if n == nil {
				continue
			}
			if !p.matches(n) {
				continue
			}
			out = append(out, n)
			if len(out) >= limit {
				break
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// taintEligibleKinds 污点分析候选节点白名单，仅这类节点可作为数据流源头/汇点
var taintEligibleKinds = []basetypes.NodeKind{
	basetypes.KindFunction, basetypes.KindMethod, basetypes.KindParam,
	basetypes.KindField, basetypes.KindVariable, basetypes.KindConstant,
	basetypes.KindType, basetypes.KindInterface,
}

// TaintFinding 一组源节点、汇节点的污点匹配结果，Paths存储所有可达数据流链路
type TaintFinding struct {
	Source *basetypes.Node `json:"source"`
	Sink   *basetypes.Node `json:"sink"`
	Paths  []Path          `json:"paths"`
}

// TaintPaths 批量污点查询：分别解析源头、汇点表达式候选，对每一组源-汇执行flow_between
// 自动扩展汇点函数的所有形参节点（Agent直觉：匹配DBQuery函数代表所有入参接收污染数据）
// 返回最多limit组结果，按最优路径长度、置信度排序
func (e *Engine) TaintPaths(sourcePattern, sinkPattern TaintPattern, maxDepth, limit int) []TaintFinding {
	return e.TaintPathsWithTier(sourcePattern, sinkPattern, maxDepth, limit, "")
}

// TaintPathsWithTier 带分层过滤的批量污点查询，minTier传空等价原生TaintPaths
func (e *Engine) TaintPathsWithTier(sourcePattern, sinkPattern TaintPattern, maxDepth, limit int, minTier string) []TaintFinding {
	if e == nil || e.g == nil {
		return nil
	}
	if maxDepth <= 0 {
		maxDepth = DefaultMaxDepth
	}
	if limit <= 0 {
		limit = 20
	}
	sources := e.ResolveCandidates(sourcePattern, 0)
	rawSinks := e.ResolveCandidates(sinkPattern, 0)
	sinks := e.expandSinkCandidates(rawSinks)
	if len(sources) == 0 || len(sinks) == 0 {
		return nil
	}
	var findings []TaintFinding
	for _, src := range sources {
		for _, sink := range sinks {
			if src.ID == sink.ID {
				continue
			}
			paths := e.FlowBetweenWithTier(src.ID, sink.ID, maxDepth, DefaultMaxPaths, minTier)
			if len(paths) == 0 {
				continue
			}
			findings = append(findings, TaintFinding{
				Source: src,
				Sink:   sink,
				Paths:  paths,
			})
		}
	}
	sort.SliceStable(findings, func(i, j int) bool {
		bi, bj := bestPath(findings[i].Paths), bestPath(findings[j].Paths)
		if bi.Length() != bj.Length() {
			return bi.Length() < bj.Length()
		}
		return bi.Confidence > bj.Confidence
	})
	if len(findings) > limit {
		findings = findings[:limit]
	}
	return findings
}

// expandSinkCandidates 汇点候选扩展逻辑：匹配到函数/方法时自动追加其所有形参节点，ID去重
// 原始函数节点保留（少数场景数值直接流向函数符号本身）
func (e *Engine) expandSinkCandidates(raw []*basetypes.Node) []*basetypes.Node {
	if len(raw) == 0 || e == nil || e.g == nil {
		return raw
	}
	seen := make(map[string]struct{}, len(raw)*2)
	out := make([]*basetypes.Node, 0, len(raw)*2)
	add := func(n *basetypes.Node) {
		if n == nil {
			return
		}
		if _, ok := seen[n.ID]; ok {
			return
		}
		seen[n.ID] = struct{}{}
		out = append(out, n)
	}
	for _, n := range raw {
		add(n)
		if n.Kind != basetypes.KindFunction && n.Kind != basetypes.KindMethod {
			continue
		}
		for _, edge := range e.g.GetInEdges(n.ID) {
			if edge.Kind != basetypes.EdgeParamOf {
				continue
			}
			pNode := e.g.GetNode(edge.From)
			if pNode == nil || pNode.Kind != basetypes.KindParam {
				continue
			}
			add(pNode)
		}
	}
	return out
}

// bestPath 返回一组结果中排序最优的单条路径，无路径返回空结构体
func bestPath(paths []Path) Path {
	if len(paths) == 0 {
		return Path{}
	}
	return paths[0]
}
