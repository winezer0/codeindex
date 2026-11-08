package seed

import (
	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
)

type SeedQuery = graphquery.SeedQuery
type SeedResolvePolicy = graphquery.SeedResolvePolicy
type SeedCandidate = graphquery.SeedCandidate
type SeedResolution = graphquery.SeedResolution
type SeedQueryResult = graphquery.SeedQueryResult
type QueryRequest = graphquery.QueryRequest
type QueryResult = graphquery.QueryResult
type Path = graphquery.Path
type TraversalQuery = graphquery.TraversalQuery

type Policy = querypolicy.Policy
type Budget = querypolicy.Budget
type ReturnMode = querypolicy.ReturnMode
