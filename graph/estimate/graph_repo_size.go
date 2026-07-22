package estimate

// RepoMemoryEstimate holds the memory-size estimation result for a single repository.
// Only counts the bytes occupied by this repository's nodes and edges in the shard;
// auxiliary data such as search indices, vector indexes, etc. are excluded and calculated by separate modules.
type RepoMemoryEstimate struct {
	NodeBytes uint64 `json:"node_bytes"` // Total bytes occupied by node data
	EdgeBytes uint64 `json:"edge_bytes"` // Total bytes occupied by edge data
	NodeCount int    `json:"node_count"` // Total number of nodes
	EdgeCount int    `json:"edge_count"` // Total number of edges
}

// Total returns the combined memory bytes of nodes and edges for the repository.
func (e RepoMemoryEstimate) Total() uint64 { return e.NodeBytes + e.EdgeBytes }
