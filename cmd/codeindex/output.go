package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/zaplogs"
)

// indexOutput represents the top-level structure of JSON output.
type indexOutput struct {
	Summary indexSummary `json:"summary"`
	Nodes   []nodeOutput `json:"nodes"`
	Edges   []edgeOutput `json:"edges"`
}

// indexSummary represents the indexing result summary.
type indexSummary struct {
	RepoPrefix      string `json:"repo_prefix,omitempty"`
	NodeCount       int    `json:"node_count"`
	EdgeCount       int    `json:"edge_count"`
	FileCount       int    `json:"file_count"`
	EntryPointCount int    `json:"entry_point_count,omitempty"`
	DurationMs      int64  `json:"duration_ms"`
	IndexedAt       string `json:"indexed_at"`
}

// nodeOutput represents the node JSON output structure.
type nodeOutput struct {
	ID           string         `json:"id"`
	Kind         string         `json:"kind"`
	Name         string         `json:"name"`
	QualName     string         `json:"qual_name,omitempty"`
	FilePath     string         `json:"file_path"`
	StartLine    int            `json:"start_line"`
	StartCol     int            `json:"start_col,omitempty"`
	EndLine      int            `json:"end_line,omitempty"`
	EndCol       int            `json:"end_col,omitempty"`
	Language     string         `json:"language"`
	PkgName      string         `json:"pkg_name,omitempty"`
	TypeName     string         `json:"type_name,omitempty"`
	RepoPrefix   string         `json:"repo_prefix,omitempty"`
	WorkspaceID  string         `json:"workspace_id,omitempty"`
	RepositoryID string         `json:"repository_id,omitempty"`
	ProjectID    string         `json:"project_id,omitempty"`
	ScopeID      string         `json:"scope_id,omitempty"`
	Meta         map[string]any `json:"meta,omitempty"`
}

// edgeOutput represents the edge JSON output structure.
type edgeOutput struct {
	From            string         `json:"from"`
	To              string         `json:"to"`
	Kind            string         `json:"kind"`
	SourceFile      string         `json:"source_file"`
	Line            int            `json:"line"`
	ConfidenceLabel string         `json:"confidence_label,omitempty"`
	Origin          string         `json:"origin,omitempty"`
	Tier            string         `json:"tier,omitempty"`
	CrossRepo       bool           `json:"cross_repo,omitempty"`
	Context         string         `json:"context,omitempty"`
	ReturnUsage     string         `json:"return_usage,omitempty"`
	Alias           string         `json:"alias,omitempty"`
	Meta            map[string]any `json:"meta,omitempty"`
}

// outputJSON serializes the indexing results as JSON.
func outputJSON(store graph_store.Store, result *indexer.IndexResult, args cliArgs) error {
	out := indexOutput{
		Summary: indexSummary{
			RepoPrefix:      result.RepoPrefix,
			NodeCount:       result.NodeCount,
			EdgeCount:       result.EdgeCount,
			FileCount:       result.FileCount,
			EntryPointCount: result.EntryPointCount,
			DurationMs:      result.DurationMs,
			IndexedAt:       time.Now().UTC().Format(time.RFC3339),
		},
	}

	nodes, err := graph_store.ReadAllNodesStrict(context.Background(), store)
	if err != nil {
		return fmt.Errorf("read graph nodes: %w", err)
	}
	out.Nodes = make([]nodeOutput, 0, len(nodes))
	for _, n := range nodes {
		if n == nil {
			continue
		}
		out.Nodes = append(out.Nodes, nodeOutput{
			ID:           n.ID,
			Kind:         string(n.Kind),
			Name:         n.Name,
			QualName:     n.QualName,
			FilePath:     n.FilePath,
			StartLine:    n.StartLine,
			StartCol:     n.StartCol,
			EndLine:      n.EndLine,
			EndCol:       n.EndCol,
			Language:     n.Language,
			PkgName:      n.PkgName,
			TypeName:     n.TypeName,
			RepoPrefix:   n.RepoPrefix,
			WorkspaceID:  n.WorkspaceID,
			RepositoryID: n.RepositoryID,
			ProjectID:    n.ProjectID,
			ScopeID:      n.ScopeID,
			Meta:         n.Meta,
		})
	}

	edges, err := graphquery.AllEdgesContext(context.Background(), store, edgeFilterOptions(args))
	if err != nil {
		return fmt.Errorf("read graph edges: %w", err)
	}
	out.Edges = make([]edgeOutput, 0, len(edges))
	for _, e := range edges {
		if e == nil {
			continue
		}
		out.Edges = append(out.Edges, edgeOutput{
			From:            e.From,
			To:              e.To,
			Kind:            string(e.Kind),
			SourceFile:      e.SourceFile,
			Line:            e.Line,
			ConfidenceLabel: e.ConfidenceLabel,
			Origin:          e.Origin,
			Tier:            e.ResolutionTier(),
			CrossRepo:       e.CrossRepo,
			Context:         e.Context,
			ReturnUsage:     e.ReturnUsage,
			Alias:           e.Alias,
			Meta:            e.Meta,
		})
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
	zaplogs.Infof("json output written path=%s", outputPath)
	return nil
}

func jsonOutputPath(path string) string {
	if path == "" {
		return "codeindex.json"
	}
	return path
}

// outputSQLite outputs the SQLite indexing results.
func outputSQLite(store *graph_sqlite.Store, result *indexer.IndexResult) error {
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
	zaplogs.Infof("sqlite database written generated_nodes=%d generated_edges=%d stored_nodes=%d stored_edges=%d files=%d",
		result.NodeCount, result.EdgeCount,
		nodeCount, edgeCount, result.FileCount)
	return nil
}
