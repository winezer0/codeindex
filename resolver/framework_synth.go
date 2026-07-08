package resolver

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/parser/basetypes"
)

// 框架分发（framework-dispatch）合成器引擎。
//
// 直接的 AST/LSP 解析只能落定编译器可见的调用。然而大量真实的调用边
// 是由*框架*在运行时接线的，对静态解析不可见：gRPC 客户端 stub 被分发
// 到其服务端 handler、Temporal workflow 代理被分发到其 activity、事件
// 在进程内 channel 的一端发布而在另一端被处理、JS bridge 方法被路由到
// 其原生实现。
//
// FrameworkSynthesizer 是对这样一类边进行物化的 pass 的插件契约。每个
// 合成器都是全量重算且幂等的 pass：它从持久化的图状态（占位边及其 Meta
// 标记、共享的 topic 节点、注册调用边）推导出它所拥有的每条边，使得对
// 任意端点的重新索引都能重新落定或撤销该边，而不会留下陈旧边——
// graph.AddEdge 按边键去重，graph.EvictFile 在两个方向上丢弃某节点的
// 边。合成器落定的每条边都会被盖上 provenance（StampSynthesized），使
// 其来源可审计，且 `analyze kind=synthesizers` 汇总可将其归因。
//
// 该引擎是唯一的编排点：索引器在每个 settle 点（全量索引、watcher 重新
// 索引、增量重新索引）调用 RunFrameworkSynthesizers，而不是直接调用每个
// pass，因此新增一个合成器（一个原生 bridge 解析器、一个 event-channel
// pass）只需在 defaultFrameworkSynthesizers 中加一行，而不必在六个调用
// 点处修改。
type FrameworkSynthesizer interface {
	// Name is the stable provenance tag stamped on every edge the
	// synthesizer lands (lower-kebab, e.g. "grpc-stub", "event-channel").
	Name() string
	// Synthesize runs the pass over g and returns the number of edges the
	// synthesizer owns (landed on a real target) after this run.
	Synthesize(g graph_store.Store) int
}

// Edge.Meta 中由 StampSynthesized 填充的元数据键常量
const (
	// MetaSynthesizedBy 记录生成这条关联边的合成器名称
	MetaSynthesizedBy = "synthesized_by"
	// MetaProvenance 标记该边是基于启发式规则推导生成，并非编译器校验得出的确定事实
	MetaProvenance = "provenance"
	// ProvenanceHeuristic 所有框架合成器统一写入 MetaProvenance 的固定值，代表该边是框架调用链路推导得出的结果
	ProvenanceHeuristic = "heuristic"
)

// 每个合成器稳定的 provenance 名称。既用作注册表标签（用于报告分组），
// 也用作盖在每条落定边上的值，因此二者不会漂移。
const (
	SynthGRPCStub     = "grpc-stub"
	SynthTemporalStub = "temporal-stub"
	SynthEventChannel = "event-channel"
	SynthSwiftObjC    = "swift-objc-bridge"
	SynthReactNative  = "react-native-bridge"
	SynthExpoModules  = "expo-modules-bridge"
	SynthFabric       = "fabric-codegen"
	SynthMyBatis      = "mybatis"
	SynthRustScope    = "rust-scope"
	SynthSQLCallsite  = "sql-callsite"
	SynthStoreFactory = "store-factory"
	SynthSpeculative  = "speculative-dispatch"
)

// StampSynthesized 将一条边标记为框架合成器的产物：由哪个合成器生成
// （name），以及它是一次启发式物化。对 Meta map 为 nil 的边是安全的。
func StampSynthesized(e *basetypes.Edge, name string) {
	if e == nil {
		return
	}
	if e.Meta == nil {
		e.Meta = map[string]any{}
	}
	e.Meta[MetaSynthesizedBy] = name
	if _, ok := e.Meta[MetaProvenance]; !ok {
		e.Meta[MetaProvenance] = ProvenanceHeuristic
	}
}

// UnstampSynthesized 清除一条边从合成器获得的 provenance 标记。在某个
// pass 重新孤立一条边（其目标已消失）时调用，使该边重新表现为一条普通
// 占位边。
func UnstampSynthesized(e *basetypes.Edge) {
	if e == nil || e.Meta == nil {
		return
	}
	delete(e.Meta, MetaSynthesizedBy)
	delete(e.Meta, MetaProvenance)
}

// synthFunc adapts a plain pass function into a FrameworkSynthesizer so
// the existing passes (ResolveGRPCStubCalls, …) register without a
// wrapper type each.
type synthFunc struct {
	name string
	fn   func(graph_store.Store) int
}

func (s synthFunc) Name() string                       { return s.name }
func (s synthFunc) Synthesize(g graph_store.Store) int { return s.fn(g) }

// defaultFrameworkSynthesizers returns the registered framework
// synthesizers in run order. Order is load-bearing: every synthesizer
// here runs after InferImplements/InferOverrides (some depend on the
// EdgeImplements edges they produce) and before DetectCrossRepoEdges (so
// a cross-repo synthesized call gets its parallel cross_repo_calls edge).
// Native-bridge resolvers append to this slice.
func defaultFrameworkSynthesizers() []FrameworkSynthesizer {
	return []FrameworkSynthesizer{
		synthFunc{name: SynthGRPCStub, fn: ResolveGRPCStubCalls},
		synthFunc{name: SynthTemporalStub, fn: ResolveTemporalCalls},
		synthFunc{name: SynthEventChannel, fn: ResolveEventChannelCalls},
		synthFunc{name: SynthSwiftObjC, fn: ResolveSwiftObjCBridge},
		synthFunc{name: SynthReactNative, fn: ResolveReactNativeBridge},
		synthFunc{name: SynthExpoModules, fn: ResolveExpoModuleBridge},
		synthFunc{name: SynthFabric, fn: ResolveFabricComponents},
		synthFunc{name: SynthMyBatis, fn: ResolveMyBatisCalls},
		synthFunc{name: SynthSQLCallsite, fn: ResolveSQLCallsites},
		// Store-factory (Zustand/Redux/Pinia/MobX) indirect action calls —
		// binds getState()-chain and destructured calls to the action node.
		synthFunc{name: SynthStoreFactory, fn: ResolveStoreFactoryCalls},
		// Rust impl-block / self-receiver / module-path resolution
		// completion. Runs in the same settle window so residual
		// unresolved Rust calls land before external-call synthesis
		// classifies the rest as external.
		synthFunc{name: SynthRustScope, fn: ResolveRustScopeCalls},
	}
}

// SynthCount 是 FrameworkSynthReport 中每个合成器的结果行。
type SynthCount struct {
	Name  string `json:"name"`
	Edges int    `json:"edges"`
}

// FrameworkSynthReport 是一次 RunFrameworkSynthesizers 调用的聚合结果。
type FrameworkSynthReport struct {
	Total int          `json:"total"`
	Per   []SynthCount `json:"per_synthesizer"`
}

// RunFrameworkSynthesizers 按注册顺序对 g 运行每个已注册的框架合成器，
// 并返回每个合成器及总体的落定边计数。nil 图为 no-op。
func RunFrameworkSynthesizers(g graph_store.Store) FrameworkSynthReport {
	rep := FrameworkSynthReport{}
	if g == nil {
		return rep
	}
	for _, s := range defaultFrameworkSynthesizers() {
		n := s.Synthesize(g)
		rep.Per = append(rep.Per, SynthCount{Name: s.Name(), Edges: n})
		rep.Total += n
	}
	return rep
}
