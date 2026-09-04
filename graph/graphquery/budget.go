package graphquery

// Budget provides common bounds for graph-query work and output.
type Budget struct {
	MaxNodes      int
	MaxEdges      int
	MaxDepth      int
	MaxPaths      int
	MaxStates     int
	MaxFanout     int
	MaxCandidates int
}

// WithDefaults fills non-positive limits from defaults.
func (b Budget) WithDefaults(defaults Budget) Budget {
	if b.MaxNodes <= 0 {
		b.MaxNodes = defaults.MaxNodes
	}
	if b.MaxEdges <= 0 {
		b.MaxEdges = defaults.MaxEdges
	}
	if b.MaxDepth <= 0 {
		b.MaxDepth = defaults.MaxDepth
	}
	if b.MaxPaths <= 0 {
		b.MaxPaths = defaults.MaxPaths
	}
	if b.MaxStates <= 0 {
		b.MaxStates = defaults.MaxStates
	}
	if b.MaxFanout <= 0 {
		b.MaxFanout = defaults.MaxFanout
	}
	if b.MaxCandidates <= 0 {
		b.MaxCandidates = defaults.MaxCandidates
	}
	return b
}

// Truncation describes bounded query work without implying non-reachability.
type Truncation struct {
	Truncated    bool
	Reasons      []string
	ScannedNodes int
	ScannedEdges int
	Depth        int
}

// Reason constants provide stable truncation diagnostics across query types.
const (
	TruncationMaxNodes      = "max_nodes"
	TruncationMaxEdges      = "max_edges"
	TruncationMaxDepth      = "max_depth"
	TruncationMaxFanout     = "max_fanout"
	TruncationMaxPaths      = "max_paths"
	TruncationMaxStates     = "max_states"
	TruncationMaxCandidates = "max_candidates"
)
