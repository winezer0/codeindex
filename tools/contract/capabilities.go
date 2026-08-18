package contract

// Query capability identifiers are shared by direct callers and transport adapters.
const (
	CapabilitySymbolSearch       = "symbol_search"
	CapabilitySymbolBundleSearch = "symbol_bundle_search"
	CapabilityDeadCodeCandidates = "dead_code_candidates"
	CapabilityFileSubgraph       = "file_subgraph"
	CapabilityNodeFanCounts      = "node_fan_counts"
	CapabilityDataflowEngine     = "dataflow_query_engine"
)
