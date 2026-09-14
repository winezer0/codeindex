package traverse

import (
	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
)

type QueryRequest = graphquery.QueryRequest
type Path = graphquery.Path
type QueryResult = graphquery.QueryResult
type QueryGap = graphquery.QueryGap
type RelationContext = graphquery.RelationContext
type QueryDiagnostic = graphquery.QueryDiagnostic
type QueryStats = graphquery.QueryStats
type RelationQueryRequest = graphquery.RelationQueryRequest
type RelationQueryResult = graphquery.RelationQueryResult
type NodeScope = graphquery.NodeScope
type ContextProjector = graphquery.ContextProjector
type Truncation = graphquery.Truncation

type Policy = querypolicy.Policy
type Budget = querypolicy.Budget
type Direction = querypolicy.Direction
type ReturnMode = querypolicy.ReturnMode
type ProjectionMode = querypolicy.ProjectionMode
type ResolutionState = querypolicy.ResolutionState
type ConfidenceFilter = querypolicy.ConfidenceFilter

const (
	DirectionForward        = querypolicy.DirectionForward
	DirectionReverse        = querypolicy.DirectionReverse
	DirectionBidirectional  = querypolicy.DirectionBidirectional
	ReturnBestPairs         = querypolicy.ReturnBestPairs
	ReturnShortestPair      = querypolicy.ReturnShortestPair
	ReturnTopPaths          = querypolicy.ReturnTopPaths
	ProjectionAuto          = querypolicy.ProjectionAuto
	ProjectionPersistedOnly = querypolicy.ProjectionPersistedOnly
	ProjectionEnabled       = querypolicy.ProjectionEnabled
	StateResolved           = querypolicy.StateResolved
	StatePotential          = querypolicy.StatePotential
	StateUnresolved         = querypolicy.StateUnresolved
	DefaultMaxPaths         = querypolicy.DefaultMaxPaths
	DefaultMaxEdges         = querypolicy.DefaultMaxEdges
	TruncationMaxEdges      = graphquery.TruncationMaxEdges
)
