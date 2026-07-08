package estimate

import (
	"github.com/winezer0/codeindex/parser/basetypes"
)

// edgeStructOverhead 单条关联边固定内存开销（单位：字节）
// 包含：两个字符串指针、边类型、文件路径、行号等基础字段；
// 同时分摊出边/入边对应的切片头与映射桶开销。
// 每条边仅存储一份实体，但会同时被源节点出边列表、目标节点入边列表引用，
// 因此整体折算约 2 倍切片元素 + 映射桶的均摊开销。
const edgeStructOverhead = 144

// nodeStructOverhead 单个节点固定内存开销，单位：字节
// 包含节点结构体头部，以及分片内四类二级索引（仓库/文件/名称/限定名）的均摊引用开销
// 4 组映射表，每组按映射桶+切片元素折算约24字节，合计约100字节
// 该数值基于5万节点仓库结合 runtime.ReadMemStats 实测调校，估算误差控制在10%以内
const nodeStructOverhead = 240

// EdgeBytes 估算单条关联边 Edge 占用的内存字节数
func EdgeBytes(e *basetypes.Edge) uint64 {
	if e == nil {
		return 0
	}
	// 累加结构体基础开销 + 各字符串字段实际长度
	b := uint64(edgeStructOverhead)
	b += uint64(len(e.From) + len(e.To) + len(e.Kind) + len(e.FilePath))
	return b
}

// NodeBytes estimates the memory footprint of a single graph.Node.
func NodeBytes(n *basetypes.Node) uint64 {
	if n == nil {
		return 0
	}
	b := uint64(nodeStructOverhead)
	b += uint64(len(n.ID) + len(n.Name) + len(n.QualName) + len(n.FilePath) + len(n.Language) + len(n.RepoPrefix))
	b += MetaBytes(n.Meta)
	return b
}

// MetaBytes 估算节点元数据映射表 Node.Meta 的内存占用字节数
// 仅针对项目实际使用的类型：字符串、布尔、数值、嵌套映射、字符串切片做精准计算
// 遇到非常规未知类型时，统一使用保守固定值估算，不做递归反射解析
func MetaBytes(m map[string]any) uint64 {
	if m == nil {
		return 0
	}
	// map header + bucket amortisation for small maps.
	b := uint64(48 + 8*len(m))
	for k, v := range m {
		b += uint64(len(k)) + 16 // key entry overhead
		switch val := v.(type) {
		case string:
			b += uint64(len(val)) + 16
		case bool:
			b += 1 + 16
		case int, int32, int64, uint, uint32, uint64, float32, float64:
			b += 8 + 16
		case []string:
			b += 24 // slice header
			for _, s := range val {
				b += uint64(len(s)) + 16
			}
		case map[string]any:
			b += MetaBytes(val)
		default:
			b += 32 // unknown — leave a sensible estimate
		}
	}
	return b
}
