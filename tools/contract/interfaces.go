package contract

import "context"

// SearchService is the application-facing search surface.
type SearchService interface {
	SearchSymbols(context.Context, SearchSymbolsRequest) ([]SymbolSearchHit, error)
	SearchCode(context.Context, SearchCodeRequest) ([]CodeSearchHit, error)
	GrepCode(context.Context, GrepCodeRequest) (GrepCodeResult, error)
}

// FileService is the application-facing repository file surface.
type FileService interface {
	ReadFile(context.Context, ReadFileRequest) (ReadFileResult, error)
	CodeSnippet(context.Context, CodeSnippetRequest) (CodeSnippetResult, error)
	ListFiles(context.Context, ListFilesRequest) (ListFilesResult, error)
	GlobFiles(context.Context, GlobFilesRequest) (GlobFilesResult, error)
}

// GraphQueryService is the application-facing graph traversal and dataflow surface.
type GraphQueryService interface {
	GraphQuery(context.Context, GraphQueryRequest) (GraphQueryResult, error)
	QueryRoutes(context.Context, RouteQueryRequest) (RouteQueryResult, error)
	GetSymbolContext(context.Context, SymbolContextRequest) (SymbolContextResult, error)
	GetEnclosingCallable(context.Context, EnclosingCallableRequest) (EnclosingCallableResult, error)
	GetFileSummary(context.Context, FileSummaryRequest) (FileSummaryResult, error)
	FindCallers(context.Context, CallQueryRequest) (CallQueryResult, error)
	FindCallees(context.Context, CallQueryRequest) (CallQueryResult, error)
	TraceCallPath(context.Context, CallPathRequest) (CallPathResult, error)
	FlowBetween(context.Context, FlowBetweenRequest) (FlowBetweenResult, error)
	FindDataflowPaths(context.Context, DataflowPathsRequest) (DataflowPathsResult, error)
}

// AnalysisService is the application-facing structural analysis surface.
type AnalysisService interface {
	FindEntrypoints(context.Context, FindEntrypointsRequest) (FindEntrypointsResult, error)
	DeadCodeCandidates(context.Context, DeadCodeCandidatesRequest) (DeadCodeCandidatesResult, error)
	RiskHotspots(context.Context, RiskHotspotsRequest) (RiskHotspotsResult, error)
	DependencyImpact(context.Context, DependencyImpactRequest) (DependencyImpactResult, error)
	ExplainNodeEdges(context.Context, ExplainNodeEdgesRequest) (ExplainNodeEdgesResult, error)
}

// AuditService is the application-facing audit evidence surface.
type AuditService interface {
	GetAuditContext(context.Context, AuditContextRequest) (AuditContextResult, error)
	FindReachableSinks(context.Context, ReachableSinksRequest) (ReachableSinksResult, error)
	FindSourceToSinkCandidates(context.Context, SourceSinkCandidatesRequest) (SourceSinkCandidatesResult, error)
}

// QueryService is the composed application-facing query surface. It is
// independent of MCP so the same implementation can be called directly or
// wrapped by an MCP/HTTP adapter.
type QueryService interface {
	SearchService
	FileService
	GraphQueryService
	AnalysisService
	AuditService
	Environment(context.Context) (QueryEnvironment, error)
	CodeindexStatus(context.Context) (StatusResult, error)
}
