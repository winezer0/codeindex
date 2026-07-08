package estimate

// RepoMemoryEstimate 单仓库内存占用估算结果
// 仅统计该仓库在分片节点、边集合中占用的字节数；
// 检索索引、向量索引等其他附属数据不在此统计范围内，由独立模块计算
type RepoMemoryEstimate struct {
	NodeBytes uint64 `json:"node_bytes"` // 节点数据占用总字节数
	EdgeBytes uint64 `json:"edge_bytes"` // 边数据占用总字节数
	NodeCount int    `json:"node_count"` // 节点总数
	EdgeCount int    `json:"edge_count"` // 边总数
}

// Total 计算当前仓库节点与边的总内存占用字节数
func (e RepoMemoryEstimate) Total() uint64 { return e.NodeBytes + e.EdgeBytes }
