package callpath

import (
	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
)

type CallPathPolicy = graphquery.CallPathPolicy
type CallPath = graphquery.CallPath
type CallPathGap = graphquery.CallPathGap
type EdgeRef = graphquery.EdgeRef
type PotentialPath = graphquery.PotentialPath
type CallPathResult = graphquery.CallPathResult
type MultiTargetCallPathResult = graphquery.MultiTargetCallPathResult
type QueryStats = graphquery.QueryStats
type Truncation = graphquery.Truncation
type RelationContext = graphquery.RelationContext
type CallPathView = graphquery.CallPathView
type QueryRequest = graphquery.QueryRequest

type Budget = querypolicy.Budget
type Policy = querypolicy.Policy
type ConfidenceFilter = querypolicy.ConfidenceFilter
type ResolutionState = querypolicy.ResolutionState

const (
	StateResolved    = querypolicy.StateResolved
	StateCandidate   = querypolicy.StateCandidate
	StateUnresolved  = querypolicy.StateUnresolved
	DirectionForward = querypolicy.DirectionForward
	ReturnTopPaths   = querypolicy.ReturnTopPaths
)

var resolutionStateOf = traverse.ResolutionStateOf
var relationContext = traverse.RelationContextOf
