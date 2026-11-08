package toolscontract

import "context"

// SearchService is the application-facing search surface.
type SearchService interface {
	ResolveSymbolCandidates(context.Context, ResolveSymbolCandidatesRequest) (ResolveSymbolCandidatesResult, error)
	SearchSymbols(context.Context, SearchSymbolsRequest) ([]SymbolSearchHit, error)
	SearchCode(context.Context, SearchCodeRequest) ([]CodeSearchHit, error)
	GrepCode(context.Context, GrepCodeRequest) (GrepCodeResult, error)
}

// FileService is the application-facing repository file surface.
type FileService interface {
	ReadFile(context.Context, ReadFileRequest) (ReadFileResult, error)
	GlobFiles(context.Context, GlobFilesRequest) (GlobFilesResult, error)
}

// GraphQueryService is the application-facing graph traversal and dataflow surface.
type GraphQueryService interface {
	GraphQuery(context.Context, GraphQueryRequest) (GraphQueryResult, error)
	QueryRoutes(context.Context, RouteQueryRequest) (RouteQueryResult, error)
	GetSymbolContext(context.Context, SymbolContextRequest) (SymbolContextResult, error)
	GetEnclosingCallable(context.Context, EnclosingCallableRequest) (EnclosingCallableResult, error)
	GetFileSummary(context.Context, FileSummaryRequest) (FileSummaryResult, error)
	ResolveTypeEvidence(context.Context, TypeResolutionRequest) (TypeResolutionResult, error)
	QueryNodeTypeEvidence(context.Context, NodeTypeEvidenceRequest) (NodeTypeEvidenceResult, error)
	FindCallers(context.Context, CallQueryRequest) (CallQueryResult, error)
	FindCallees(context.Context, CallQueryRequest) (CallQueryResult, error)
	QueryFlowPaths(context.Context, FlowPathRequest) (FlowPathResult, error)
	QueryFlowNeighborhood(context.Context, FlowNeighborhoodRequest) (FlowNeighborhoodResult, error)
	QueryRouteSinkPaths(context.Context, RouteSinkRequest) (RouteSinkResult, error)
	QueryPathContext(context.Context, PathContextRequest) (PathContextResult, error)
}

// AnalysisService is the application-facing structural analysis surface.
type AnalysisService interface {
	FindEntrypoints(context.Context, FindEntrypointsRequest) (FindEntrypointsResult, error)
	RiskHotspots(context.Context, RiskHotspotsRequest) (RiskHotspotsResult, error)
	DependencyImpact(context.Context, DependencyImpactRequest) (DependencyImpactResult, error)
	ExplainNodeEdges(context.Context, ExplainNodeEdgesRequest) (ExplainNodeEdgesResult, error)
}

// AuditService is the application-facing audit evidence surface.
type AuditService interface {
	GetAuditContext(context.Context, AuditContextRequest) (AuditContextResult, error)
	FindReachableSinks(context.Context, ReachableSinksRequest) (ReachableSinksResult, error)
}

// QueryService is the composed application-facing query surface. It is
// independent of MCP so the same implementation can be called directly or
// wrapped by an MCP/HTTP adapter.
type QueryService interface {
	GraphContextService
	CatalogService
	ProjectCatalogService
	ImportCatalogService
	StatisticsService
	PreparationQueryService
	SearchService
	FileService
	GraphQueryService
	AnalysisService
	AuditService
	Environment(context.Context) (QueryEnvironment, error)
	CodeindexStatus(context.Context) (StatusResult, error)
	SnapshotIdentity(context.Context) (string, error)
}
