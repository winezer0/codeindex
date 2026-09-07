package graphquery

// QueryEngine groups independently owned graph-query capabilities.
type QueryEngine struct {
	Traverse TraversalQuery
	Seed     SeedQueryService
}

// NewQueryEngine assembles graph-query capabilities without compatibility forwarding.
func NewQueryEngine(traversal TraversalQuery, seed SeedQueryService) *QueryEngine {
	return &QueryEngine{Traverse: traversal, Seed: seed}
}
