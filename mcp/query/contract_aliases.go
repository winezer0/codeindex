package query

import "github.com/winezer0/codeindex/mcp/contract"

type (
	NodeInfo                    = contract.NodeInfo
	EdgeInfo                    = contract.EdgeInfo
	StatusResult                = contract.StatusResult
	GraphSummary                = contract.GraphSummary
	RepoIndex                   = contract.RepoIndex
	SearchSymbolsRequest        = contract.SearchSymbolsRequest
	SymbolSearchHit             = contract.SymbolSearchHit
	SymbolContextRequest        = contract.SymbolContextRequest
	SymbolContextResult         = contract.SymbolContextResult
	FileSummaryRequest          = contract.FileSummaryRequest
	FileSummaryResult           = contract.FileSummaryResult
	CallQueryRequest            = contract.CallQueryRequest
	CallQueryResult             = contract.CallQueryResult
	CallPathRequest             = contract.CallPathRequest
	CallPathResult              = contract.CallPathResult
	Gap                         = contract.Gap
	GraphPath                   = contract.GraphPath
	FlowBetweenRequest          = contract.FlowBetweenRequest
	FlowBetweenResult           = contract.FlowBetweenResult
	DataflowPathsRequest        = contract.DataflowPathsRequest
	DataflowPathsResult         = contract.DataflowPathsResult
	FindEntrypointsRequest      = contract.FindEntrypointsRequest
	EntrypointFinding           = contract.EntrypointFinding
	FindEntrypointsResult       = contract.FindEntrypointsResult
	DeadCodeCandidatesRequest   = contract.DeadCodeCandidatesRequest
	DeadCodeCandidate           = contract.DeadCodeCandidate
	DeadCodeCandidatesResult    = contract.DeadCodeCandidatesResult
	RiskHotspotsRequest         = contract.RiskHotspotsRequest
	RiskHotspot                 = contract.RiskHotspot
	RiskHotspotsResult          = contract.RiskHotspotsResult
	DependencyImpactRequest     = contract.DependencyImpactRequest
	DependencyImpactResult      = contract.DependencyImpactResult
	ExplainNodeEdgesRequest     = contract.ExplainNodeEdgesRequest
	EdgeExplanation             = contract.EdgeExplanation
	ExplainNodeEdgesResult      = contract.ExplainNodeEdgesResult
	QueryEnvironment            = contract.QueryEnvironment
	PreparationResult           = contract.PreparationResult
	AuditContextRequest         = contract.AuditContextRequest
	AuditContextResult          = contract.AuditContextResult
	ReachableSinksRequest       = contract.ReachableSinksRequest
	ReachableSinksResult        = contract.ReachableSinksResult
	SourceSinkCandidatesRequest = contract.SourceSinkCandidatesRequest
	SourceSinkCandidate         = contract.SourceSinkCandidate
	SourceSinkCandidatesResult  = contract.SourceSinkCandidatesResult
)

const (
	QueryContractVersion       = contract.QueryContractVersion
	TruncationReasonLimit      = contract.TruncationReasonLimit
	TruncationReasonMaxDepth   = contract.TruncationReasonMaxDepth
	TruncationReasonScanBudget = contract.TruncationReasonScanBudget
)

var (
	ErrNilStore     = contract.ErrNilStore
	ErrEmptyQuery   = contract.ErrEmptyQuery
	ErrNodeNotFound = contract.ErrNodeNotFound
)
