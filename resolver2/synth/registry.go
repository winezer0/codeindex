// Package synth 提供框架合成器的注册和编排引擎。
//
// 框架合成器（Framework Synthesizer）负责物化那些静态解析不可见的调用边——
// 典型如 gRPC 客户端 stub→服务端 handler、Temporal workflow→activity、
// JS bridge 方法路由、MyBatis SQL 映射调用等。
//
// 每个合成器是全量重算且幂等的 pass：从持久化的图状态推导出它拥有的所有边。
// 任意端点的重新索引都能重新生成或撤销旧边，不会留下陈旧边。
//
// 该包是唯一的编排点，索引器调用 Run() 而不是直接调用每个 pass，
// 新增合成器只需在 Default() 列表中加一行，不必修改多个调用点。
package synth

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver2/core"
	"github.com/winezer0/parser/basetypes"
)

// Edge.Meta 中由 Stamp 填充的元数据键常量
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

// Registry 管理框架合成器的注册和编排。
type Registry struct {
	resolvers []core.Resolver
}

// NewRegistry 创建空的合成器注册表。
func NewRegistry() *Registry {
	return &Registry{}
}

// Register 注册一个合成器组件。顺序即为执行顺序。
func (reg *Registry) Register(res ...core.Resolver) {
	reg.resolvers = append(reg.resolvers, res...)
}

// Default 返回默认的合成器列表（按执行顺序）。
// Order is load-bearing：某些合成器依赖其他合成器产出的边。
// 子包在自己的 init 中调用 plugins.RegisterInto(reg) 注入默认合成器。
func (reg *Registry) Synthesizers() []core.Resolver {
	return reg.resolvers
}

// SynthCount 是 Report 中每个合成器的结果行。
type SynthCount struct {
	Name  string `json:"name"`
	Edges int    `json:"edges"`
}

// Report 是一次 Run 调用的聚合结果。
type Report struct {
	Total int          `json:"total"`
	Per   []SynthCount `json:"per_synthesizer"`
}

// Run 按注册顺序对 g 运行每个已注册的合成器，并返回报告。
// nil 图为 no-op。
func (reg *Registry) Run(g graph_store.Store) Report {
	rep := Report{}
	if g == nil {
		return rep
	}
	for _, s := range reg.resolvers {
		n := s.Run(g)
		rep.Per = append(rep.Per, SynthCount{Name: s.Name(), Edges: n})
		rep.Total += n
	}
	return rep
}

// Stamp 将一条边标记为框架合成器的产物。
// 由哪个合成器生成（name），以及它是一次启发式物化。
// 对 Meta map 为 nil 的边是安全的。
func Stamp(e *basetypes.Edge, name string) {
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

// Unstamp 清除一条边从合成器获得的 provenance 标记。
// 在某个 pass 重新孤立一条边（其目标已消失）时调用。
func Unstamp(e *basetypes.Edge) {
	if e == nil || e.Meta == nil {
		return
	}
	delete(e.Meta, MetaSynthesizedBy)
	delete(e.Meta, MetaProvenance)
}
