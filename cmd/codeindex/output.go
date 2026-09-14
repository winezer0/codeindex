package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/internal/logging"
	"github.com/winezer0/codeindex/qualitybaseline"
	"github.com/winezer0/codeindex/resolver"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/callable"
)

// indexOutput represents the top-level structure of JSON output.
type indexOutput struct {
	Summary indexSummary `json:"summary"`
	Nodes   []nodeOutput `json:"nodes"`
	Edges   []edgeOutput `json:"edges"`
}

// indexSummary represents the indexing result summary.
type indexSummary struct {
	RepoPrefix       string                               `json:"repo_prefix,omitempty"`
	NodeCount        int                                  `json:"node_count"`
	EdgeCount        int                                  `json:"edge_count"`
	FileCount        int                                  `json:"file_count"`
	FailedFiles      []string                             `json:"failed_files,omitempty"`
	SkippedFiles     int                                  `json:"skipped_files,omitempty"`
	QuarantinedFiles int                                  `json:"quarantined_files,omitempty"`
	DurationMs       int64                                `json:"duration_ms"`
	IndexedAt        string                               `json:"indexed_at"`
	Quality          indexer.QualitySummary               `json:"quality"`
	Resolution       resolver.ResolutionReport            `json:"resolution"`
	GraphInvariants  qualitybaseline.GraphInvariantReport `json:"graph_invariants"`
}

// nodeOutput represents the node JSON output structure.
type nodeOutput struct {
	ID                  string                         `json:"id"`
	Kind                string                         `json:"kind"`
	Name                string                         `json:"name"`
	QualName            string                         `json:"qual_name,omitempty"`
	FilePath            string                         `json:"file_path"`
	StartLine           int                            `json:"start_line"`
	StartCol            int                            `json:"start_col,omitempty"`
	EndLine             int                            `json:"end_line,omitempty"`
	EndCol              int                            `json:"end_col,omitempty"`
	Language            string                         `json:"language"`
	PkgName             string                         `json:"pkg_name,omitempty"`
	TypeName            string                         `json:"type_name,omitempty"`
	RepoPrefix          string                         `json:"repo_prefix,omitempty"`
	WorkspaceID         string                         `json:"workspace_id,omitempty"`
	ProjectID           string                         `json:"project_id,omitempty"`
	ScopeID             string                         `json:"scope_id,omitempty"`
	AccessBoundaries    []basetypes.AccessBoundaryFact `json:"access_boundaries,omitempty"`
	AccessBoundaryState basetypes.AccessBoundaryState  `json:"access_boundary_state,omitempty"`
	Meta                map[string]any                 `json:"meta,omitempty"`
}

// edgeOutput represents the edge JSON output structure.
type edgeOutput struct {
	From               string                        `json:"from"`
	To                 string                        `json:"to"`
	Kind               string                        `json:"kind"`
	SourceFile         string                        `json:"source_file"`
	Line               int                           `json:"line"`
	SourceCol          int                           `json:"source_col"`
	Origin             string                        `json:"origin,omitempty"`
	OriginScore        float64                       `json:"origin_score"`
	SemanticSource     string                        `json:"semantic_source,omitempty"`
	ResolverReason     string                        `json:"resolver_reason,omitempty"`
	ResolutionState    string                        `json:"resolution_state"`
	CandidateNodeIDs   []string                      `json:"candidate_node_ids,omitempty"`
	CandidateEvidence  []basetypes.CandidateEvidence `json:"candidate_evidence,omitempty"`
	ResolutionSupports []basetypes.CandidateSupport  `json:"resolution_supports,omitempty"`
	BoundaryKind       basetypes.CallBoundaryKind    `json:"boundary_kind,omitempty"`
	Speculative        bool                          `json:"speculative,omitempty"`
	CrossRepo          bool                          `json:"cross_repo,omitempty"`
	Vias               []string                      `json:"vias,omitempty"`
	ReturnUsage        string                        `json:"return_usage,omitempty"`
	Alias              string                        `json:"alias,omitempty"`
	Meta               map[string]any                `json:"meta,omitempty"`
}

// outputJSON serializes the indexing results as JSON.
func outputJSON(store graph_store.Store, result *indexer.IndexResult, args cliArgs, loggers ...*slog.Logger) error {
	out := indexOutput{
		Summary: indexSummary{
			RepoPrefix:       result.RepoPrefix,
			NodeCount:        result.NodeCount,
			EdgeCount:        result.EdgeCount,
			FileCount:        result.FileCount,
			FailedFiles:      append([]string(nil), result.FailedFiles...),
			SkippedFiles:     result.SkippedFiles,
			QuarantinedFiles: result.QuarantinedFiles,
			DurationMs:       result.DurationMs,
			IndexedAt:        time.Now().UTC().Format(time.RFC3339),
			Quality:          result.Quality,
			Resolution:       result.Resolution,
		},
	}
	nodes, err := graph_store.ReadAllNodesStrict(context.Background(), store)
	if err != nil {
		return fmt.Errorf("read graph nodes: %w", err)
	}
	allEdges, err := graph_store.ReadAllEdgesStrict(context.Background(), store)
	if err != nil {
		return fmt.Errorf("read graph edges for invariant check: %w", err)
	}
	// Report the persisted graph counts so summaries agree with the invariant
	// audit when resolver materialization adds a node after extraction.
	out.Summary.NodeCount = len(nodes)
	out.Summary.EdgeCount = len(allEdges)
	out.Summary.GraphInvariants = qualitybaseline.ValidateGraphInvariants(nodes, allEdges)
	out.Nodes = make([]nodeOutput, 0, len(nodes))
	for _, n := range nodes {
		if n == nil {
			continue
		}
		out.Nodes = append(out.Nodes, nodeOutput{
			ID:                  n.ID,
			Kind:                string(n.Kind),
			Name:                n.Name,
			QualName:            n.QualName,
			FilePath:            n.FilePath,
			StartLine:           n.StartLine,
			StartCol:            n.StartCol,
			EndLine:             n.EndLine,
			EndCol:              n.EndCol,
			Language:            n.Language,
			PkgName:             n.PkgName,
			TypeName:            n.TypeName,
			RepoPrefix:          n.RepoPrefix,
			WorkspaceID:         n.WorkspaceID,
			ProjectID:           n.ProjectID,
			ScopeID:             n.ScopeID,
			AccessBoundaries:    callable.AccessBoundaries(n),
			AccessBoundaryState: n.AccessBoundaryState,
			Meta:                n.Meta,
		})
	}
	// Reuse the audited snapshot so invariants and JSON output describe the same graph.
	edges := traverse.FilterEdges(allEdges, edgeFilterOptions(args))
	out.Edges = make([]edgeOutput, 0, len(edges))
	for _, e := range edges {
		if e == nil {
			continue
		}
		out.Edges = append(out.Edges, edgeOutputFromEdge(e))
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal JSON: %w", err)
	}
	outputPath := jsonOutputPath(args.outFile)
	if dir := filepath.Dir(outputPath); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("create output directory: %w", err)
		}
	}
	if err := os.WriteFile(outputPath, data, 0644); err != nil {
		return fmt.Errorf("write output file: %w", err)
	}
	logging.Normalize(firstLogger(loggers)).Info("json output written", slog.String("path", outputPath))
	return nil
}
func edgeOutputFromEdge(edge *basetypes.Edge) edgeOutput {
	if edge == nil {
		return edgeOutput{}
	}
	return edgeOutput{
		From: edge.From, To: edge.To, Kind: string(edge.Kind), SourceFile: edge.SourceFile,
		Line: edge.Line, SourceCol: edge.SourceCol, Origin: edge.Origin, OriginScore: basetypes.OriginScore(edge.Origin),
		SemanticSource:     edgeMetaString(edge, basetypes.MetaSemanticSource),
		ResolverReason:     edgeMetaString(edge, basetypes.MetaResolverReason),
		ResolutionState:    string(traverse.ResolutionStateOf(edge)),
		CandidateNodeIDs:   traverse.ExplicitCandidateNodeIDsFromEdge(edge),
		CandidateEvidence:  traverse.CandidateEvidenceFromEdge(edge),
		ResolutionSupports: traverse.ResolutionSupportsFromEdge(edge),
		BoundaryKind:       edge.BoundaryKind,
		Speculative:        edge.Origin == basetypes.OriginSpeculative, CrossRepo: edge.CrossRepo,
		Vias: append([]string(nil), edge.Vias...), ReturnUsage: edge.MetaReturnUsage(), Alias: edge.Alias, Meta: edge.Meta,
	}
}
func edgeMetaString(edge *basetypes.Edge, key string) string {
	if edge == nil || edge.Meta == nil {
		return ""
	}
	value, ok := edge.Meta[key].(string)
	if !ok {
		return ""
	}
	return value
}
func edgeMetaBool(edge *basetypes.Edge, key string) bool {
	if edge == nil || edge.Meta == nil {
		return false
	}
	value, ok := edge.Meta[key].(bool)
	return ok && value
}
func jsonOutputPath(path string) string {
	if path == "" {
		return "codeindex.json"
	}
	return path
}

// outputSQLite outputs the SQLite indexing results.
func outputSQLite(store *graph_sqlite.Store, result *indexer.IndexResult, loggers ...*slog.Logger) error {
	if err := store.CheckpointWAL(); err != nil {
		return fmt.Errorf("sqlite checkpoint: %w", err)
	}
	nodeCount, err := graph_store.ReadNodeCountStrict(context.Background(), store)
	if err != nil {
		return fmt.Errorf("read sqlite node count: %w", err)
	}
	edgeCount, err := graph_store.ReadEdgeCountStrict(context.Background(), store)
	if err != nil {
		return fmt.Errorf("read sqlite edge count: %w", err)
	}
	logging.Normalize(firstLogger(loggers)).Info("sqlite database written",
		slog.Int("generated_nodes", result.NodeCount), slog.Int("generated_edges", result.EdgeCount),
		slog.Int("stored_nodes", nodeCount), slog.Int("stored_edges", edgeCount), slog.Int("files", result.FileCount))
	return nil
}
func firstLogger(loggers []*slog.Logger) *slog.Logger {
	if len(loggers) == 0 {
		return nil
	}
	return loggers[0]
}
