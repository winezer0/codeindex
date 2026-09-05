package graphquery

// QueryEngine groups independently owned graph-query capabilities.
type QueryEngine struct {
	Traverse TraversalQuery
	CallPath CallPathQuery
	Seed     SeedQueryService
}

// NewQueryEngine assembles graph-query capabilities without compatibility forwarding.
func NewQueryEngine(traversal TraversalQuery, callPath CallPathQuery, seed SeedQueryService) *QueryEngine {
	return &QueryEngine{Traverse: traversal, CallPath: callPath, Seed: seed}
}
