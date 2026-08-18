package contract

import "context"

// QueryService is the application-facing query surface. It is deliberately
// independent of MCP so the same implementation can be called directly or
// wrapped by an MCP/HTTP adapter.
type QueryService interface {
	Environment(context.Context) (QueryEnvironment, error)
	CodeindexStatus(context.Context) (StatusResult, error)
	SearchSymbols(context.Context, SearchSymbolsRequest) ([]SymbolSearchHit, error)
	SearchCode(context.Context, SearchCodeRequest) ([]CodeSearchHit, error)
	GrepCode(context.Context, GrepCodeRequest) (GrepCodeResult, error)
	ReadFile(context.Context, ReadFileRequest) (ReadFileResult, error)
	CodeSnippet(context.Context, CodeSnippetRequest) (CodeSnippetResult, error)
	ListFiles(context.Context, ListFilesRequest) (ListFilesResult, error)
	GlobFiles(context.Context, GlobFilesRequest) (GlobFilesResult, error)
	GraphQuery(context.Context, GraphQueryRequest) (GraphQueryResult, error)
	GetSymbolContext(context.Context, SymbolContextRequest) (SymbolContextResult, error)
	GetFileSummary(context.Context, FileSummaryRequest) (FileSummaryResult, error)
	FindCallers(context.Context, CallQueryRequest) (CallQueryResult, error)
	FindCallees(context.Context, CallQueryRequest) (CallQueryResult, error)
	TraceCallPath(context.Context, CallPathRequest) (CallPathResult, error)
	FlowBetween(context.Context, FlowBetweenRequest) (FlowBetweenResult, error)
	FindDataflowPaths(context.Context, DataflowPathsRequest) (DataflowPathsResult, error)
	FindEntrypoints(context.Context, FindEntrypointsRequest) (FindEntrypointsResult, error)
	DeadCodeCandidates(context.Context, DeadCodeCandidatesRequest) (DeadCodeCandidatesResult, error)
	RiskHotspots(context.Context, RiskHotspotsRequest) (RiskHotspotsResult, error)
	DependencyImpact(context.Context, DependencyImpactRequest) (DependencyImpactResult, error)
	ExplainNodeEdges(context.Context, ExplainNodeEdgesRequest) (ExplainNodeEdgesResult, error)
	GetAuditContext(context.Context, AuditContextRequest) (AuditContextResult, error)
	FindReachableSinks(context.Context, ReachableSinksRequest) (ReachableSinksResult, error)
	FindSourceToSinkCandidates(context.Context, SourceSinkCandidatesRequest) (SourceSinkCandidatesResult, error)
}

// FileService is the narrow direct-call contract for repository file tools.
type FileService interface {
	ReadFile(context.Context, ReadFileRequest) (ReadFileResult, error)
	CodeSnippet(context.Context, CodeSnippetRequest) (CodeSnippetResult, error)
	ListFiles(context.Context, ListFilesRequest) (ListFilesResult, error)
	GlobFiles(context.Context, GlobFilesRequest) (GlobFilesResult, error)
}
