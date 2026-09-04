package graphquery

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// RawVulnerabilityResult preserves query paths, endpoint candidates, and traversal diagnostics.
type RawVulnerabilityResult struct {
	QueryResult
	Sources []SeedCandidate            `json:"sources,omitempty"`
	Targets []SeedCandidate            `json:"targets,omitempty"`
	Nodes   map[string]*basetypes.Node `json:"nodes,omitempty"`
}

// RawFromQueryResultContext converts a query result and captures its graph
// nodes under the supplied request context.
func RawFromQueryResultContext(ctx context.Context, result QueryResult, reader graph_store.ContextQueryReader) (RawVulnerabilityResult, error) {
	if err := contextError(ctx); err != nil {
		return RawVulnerabilityResult{}, err
	}
	contextReader, err := graph_store.RequireContextQueryReader(reader)
	if err != nil {
		return RawVulnerabilityResult{}, err
	}
	nodes, err := collectResultNodesContext(ctx, contextReader, result)
	if err != nil {
		return RawVulnerabilityResult{}, err
	}
	return RawVulnerabilityResult{QueryResult: result, Nodes: nodes}, nil
}

// RawContext converts a query result and captures its graph nodes under the
// supplied request context.
func (r QueryResult) RawContext(ctx context.Context, reader graph_store.ContextQueryReader) (RawVulnerabilityResult, error) {
	return RawFromQueryResultContext(ctx, r, reader)
}

// SourceFile identifies a source file for a source provider.
type SourceFile struct {
	WorkspaceID string `json:"workspace_id,omitempty"`
	ScopeID     string `json:"scope_id,omitempty"`
	RepoPrefix  string `json:"repo_prefix,omitempty"`
	ProjectID   string `json:"project_id,omitempty"`
	Path        string `json:"path"`
}

// SourceSpan identifies an inclusive source line range.
type SourceSpan struct {
	FilePath  string `json:"file_path,omitempty"`
	StartLine int    `json:"start_line"`
	StartCol  int    `json:"start_col,omitempty"`
	EndLine   int    `json:"end_line,omitempty"`
	EndCol    int    `json:"end_col,omitempty"`
}

// SourceLine is one numbered line returned by a source provider.
type SourceLine struct {
	Number int    `json:"number"`
	Text   string `json:"text"`
}

// SourceSnippet contains source text or an unavailable-source diagnostic.
type SourceSnippet struct {
	Span      SourceSpan   `json:"span"`
	Lines     []SourceLine `json:"lines,omitempty"`
	Text      string       `json:"text,omitempty"`
	Available bool         `json:"available"`
	Truncated bool         `json:"truncated,omitempty"`
	Error     string       `json:"error,omitempty"`
}

// SourceProvider loads source snippets without mutating the graph.
type SourceProvider interface {
	ReadSpan(context.Context, SourceFile, SourceSpan) (SourceSnippet, error)
}

// NodeSnapshot is a stable, read-only view of a graph node or unresolved ToNode.
type NodeSnapshot struct {
	ID                string                      `json:"id"`
	Kind              basetypes.NodeKind          `json:"kind,omitempty"`
	Name              string                      `json:"name,omitempty"`
	QualName          string                      `json:"qual_name,omitempty"`
	PkgName           string                      `json:"pkg_name,omitempty"`
	TypeName          string                      `json:"type_name,omitempty"`
	Method            string                      `json:"method,omitempty"`
	FilePath          string                      `json:"file_path,omitempty"`
	StartLine         int                         `json:"start_line,omitempty"`
	StartCol          int                         `json:"start_col,omitempty"`
	EndLine           int                         `json:"end_line,omitempty"`
	EndCol            int                         `json:"end_col,omitempty"`
	Language          string                      `json:"language,omitempty"`
	Ecosys            string                      `json:"ecosys,omitempty"`
	ModuleClass       basetypes.ModuleClass       `json:"module_class,omitempty"`
	ResolutionState   basetypes.ResolutionState   `json:"resolution_state,omitempty"`
	DeclarationOrigin basetypes.DeclarationOrigin `json:"declaration_origin,omitempty"`
	BoundaryKind      basetypes.CallBoundaryKind  `json:"boundary_kind,omitempty"`
	RepoPrefix        string                      `json:"repo_prefix,omitempty"`
	WorkspaceID       string                      `json:"workspace_id,omitempty"`
	ProjectID         string                      `json:"project_id,omitempty"`
	ScopeID           string                      `json:"scope_id,omitempty"`
	ArgCount          *basetypes.ArityRange       `json:"arg_count,omitempty"`
	Meta              map[string]any              `json:"meta,omitempty"`
	Resolved          bool                        `json:"resolved"`
	Definition        *SourceSnippet              `json:"definition,omitempty"`
}

// VulnerabilityEndpoint combines a hydrated node with seed candidate evidence.
type VulnerabilityEndpoint struct {
	Node      NodeSnapshot `json:"node"`
	Score     float64      `json:"score,omitempty"`
	Reason    string       `json:"reason,omitempty"`
	Ambiguous bool         `json:"ambiguous,omitempty"`
	Evidence  []string     `json:"evidence,omitempty"`
}

// ChainHop connects two hydrated nodes through one original graph edge.
type ChainHop struct {
	From     NodeSnapshot    `json:"from"`
	Edge     *basetypes.Edge `json:"edge,omitempty"`
	To       NodeSnapshot    `json:"to"`
	CallSite *SourceSnippet  `json:"call_site,omitempty"`
}

// VulnerabilityChain is a raw path enriched with node metadata and optional source snippets.
type VulnerabilityChain struct {
	Path       Path                  `json:"path"`
	Source     VulnerabilityEndpoint `json:"source"`
	Sink       VulnerabilityEndpoint `json:"sink"`
	Confidence float64               `json:"confidence"`
	Hops       []ChainHop            `json:"hops,omitempty"`
}

// HydrateOptions controls which source snippets are loaded for a chain.
type HydrateOptions struct {
	IncludeDefinitions bool
	IncludeCallSites   bool
}

// PathHydrator expands graph IDs into node metadata and optional source snippets.
type PathHydrator struct {
	reader  graph_store.ContextQueryReader
	source  SourceProvider
	options HydrateOptions
}

// NewPathHydrator creates a hydrator whose graph reads honor request context.
func NewPathHydrator(reader graph_store.ContextQueryReader, source SourceProvider, options ...HydrateOptions) *PathHydrator {
	configured := HydrateOptions{IncludeDefinitions: true, IncludeCallSites: true}
	if len(options) > 0 {
		configured = options[0]
	}
	return &PathHydrator{reader: reader, source: source, options: configured}
}
