package policy

const (
	// DefaultMaxPaths is the shared default path result bound.
	DefaultMaxPaths = 100
	// DefaultMaxEdges is the shared default edge work bound.
	DefaultMaxEdges = 10000
	// DefaultMaxContextDepth bounds invocation-sensitive frame nesting.
	DefaultMaxContextDepth = 4
	// DefaultMaxNodeOccurrences includes the first visit in each individual path.
	DefaultMaxNodeOccurrences = 2
)

// Budget provides common bounds for graph-query work and output.
type Budget struct {
	MaxNodes        int
	MaxEdges        int
	MaxDepth        int
	MaxPaths        int
	MaxStates       int
	MaxFanout       int
	MaxCandidates   int
	MaxContextDepth int
	// MaxNodeOccurrences bounds exact node IDs per path, independently of invocation state.
	MaxNodeOccurrences int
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
	if b.MaxContextDepth <= 0 {
		b.MaxContextDepth = defaults.MaxContextDepth
	}
	if b.MaxNodeOccurrences <= 0 {
		b.MaxNodeOccurrences = defaults.MaxNodeOccurrences
	}
	return b
}
