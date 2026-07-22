// Package main is the CLI entry point for codeindex.
//
// Usage:
//
//	# Single-repo mode (auto-discovers repoPrefix)
//	codeindex --repo <path> --output json --out-file result.json
//
//	# Explicitly specify repoPrefix (overrides auto-discovery)
//	codeindex --repo <path> --repo-prefix my-org/my-repo --output json
//
//	# SQLite persistent output
//	codeindex --repo <path> --output sqlite --out-file result.sqlite
//
// Features:
//   - Auto-discovers repoPrefix (go.mod → package.json → Cargo.toml → git remote → dirname)
//   - Auto-detects workspace monorepo and expands to multi-repo mode
//   - Supports both JSON and SQLite output formats
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/precontext"
	"github.com/winezer0/parser/tsmgr"
	"go.uber.org/zap"
)

// outputFormat defines the supported output format types.
type outputFormat string

const (
	formatJSON   outputFormat = "json"
	formatSQLite outputFormat = "sqlite"
)

// cliArgs represents the set of command-line arguments.
type cliArgs struct {
	repoPath           string
	format             outputFormat
	outFile            string
	repoPrefix         string
	workspace          string
	workers            int
	disLSP             bool // --dis-lsp disables LSP
	disSCIP            bool // --dis-scip disables SCIP
	disCrash           bool // --dis-crash disables crash isolation
	minConfidence      float64
	includeSpeculative bool
	onlyPrecise        bool
	origins            string
	tiers              string
}

func main() {
	args := parseFlags()

	if err := runIndex(context.Background(), args); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

// parseFlags parses and validates command-line arguments.
func parseFlags() cliArgs {
	var args cliArgs

	flag.StringVar(&args.repoPath, "repo", "", "Path to repository root (required)")
	flag.StringVar((*string)(&args.format), "output", "json", "Output format: json or sqlite")
	flag.StringVar(&args.outFile, "out-file", "", "Output file path (default: stdout for json, codeindex.sqlite for sqlite)")
	flag.StringVar(&args.repoPrefix, "repo-prefix", "", "Repository prefix (auto-detected if not set)")
	flag.StringVar(&args.workspace, "workspace", "", "Workspace ID (auto-detected for monorepo)")
	flag.IntVar(&args.workers, "workers", 4, "Number of concurrent workers")
	flag.BoolVar(&args.disLSP, "dis-lsp", false, "Disable LSP-assisted resolution (enabled by default)")
	flag.BoolVar(&args.disSCIP, "dis-scip", false, "Disable SCIP semantic indexing (enabled by default)")
	flag.BoolVar(&args.disCrash, "dis-crash", false, "Disable crash isolation subprocess parsing (enabled by default)")
	flag.Float64Var(&args.minConfidence, "min-confidence", 0, "Minimum Origin/Tier-derived confidence for JSON edges")
	flag.BoolVar(&args.includeSpeculative, "include-speculative", false, "Include speculative JSON edges")
	flag.BoolVar(&args.onlyPrecise, "only-precise", false, "Only include LSP/AST precise JSON edges")
	flag.StringVar(&args.origins, "origin", "", "Comma-separated Origin allowlist for JSON edges")
	flag.StringVar(&args.tiers, "tier", "", "Comma-separated Tier allowlist for JSON edges")
	flag.Parse()

	if args.repoPath == "" {
		fmt.Fprintln(os.Stderr, "Error: --repo is required")
		flag.Usage()
		os.Exit(1)
	}

	switch args.format {
	case formatJSON, formatSQLite:
		// valid
	default:
		fmt.Fprintf(os.Stderr, "Error: unsupported output format %q (supported: json, sqlite)\n", args.format)
		os.Exit(1)
	}

	// Validate that the repository path exists.
	if info, err := os.Stat(args.repoPath); err != nil {
		fmt.Fprintf(os.Stderr, "Error: cannot access repo path %q: %v\n", args.repoPath, err)
		os.Exit(1)
	} else if !info.IsDir() {
		fmt.Fprintf(os.Stderr, "Error: repo path %q is not a directory\n", args.repoPath)
		os.Exit(1)
	}

	return args
}

// runIndex executes the indexing pipeline and outputs the results.
func runIndex(ctx context.Context, args cliArgs) error {
	absRepo, err := filepath.Abs(args.repoPath)
	if err != nil {
		return fmt.Errorf("resolve repo path: %w", err)
	}

	layout := precontext.ScanLayout(precontext.ScanInput{
		RootPath:    absRepo,
		RepoPrefix:  args.repoPrefix,
		WorkspaceID: args.workspace,
	})
	if len(layout.Repos) == 0 {
		if len(layout.Errors) > 0 {
			return fmt.Errorf("scan precontext: %w", layout.Errors[0])
		}
		return fmt.Errorf("scan precontext: no repositories discovered")
	}

	// Create logger.
	logger := zap.NewNop()

	// Create language extractor registry.
	reg := tsmgr.NewRegistry()
	reg.RegisterAll()

	repos := layout.Repos

	if len(repos) == 1 {
		// Single-repo mode.
		return runSingleRepo(ctx, repos[0], args, logger, reg)
	}

	// Multi-repo mode (workspace monorepo).
	return runMultiRepo(ctx, repos, args, logger, reg)
}

// runSingleRepo executes single-repo indexing.
func runSingleRepo(ctx context.Context, repoCtx *precontext.Context, args cliArgs, logger *zap.Logger, reg *tsmgr.Registry) error {
	cfg := buildConfig(args, repoCtx)

	// Select storage backend based on output format.
	store, sqliteStore, err := createStore(args)
	if err != nil {
		return err
	}

	// Create indexer.
	idx, err := indexer.New(store, reg, cfg, logger)
	if err != nil {
		return fmt.Errorf("create indexer: %w", err)
	}
	defer idx.Close()

	// Execute indexing.
	fmt.Fprintf(os.Stderr, "Indexing repository: %s\n", repoCtx.Repo.RootPath)
	fmt.Fprintf(os.Stderr, "  repo-prefix: %s", repoCtx.Repo.RepoPrefix)
	if repoCtx.Repo.WorkspaceID != "" {
		fmt.Fprintf(os.Stderr, "  workspace: %s", repoCtx.Repo.WorkspaceID)
	}
	fmt.Fprintln(os.Stderr)

	result, err := idx.IndexPrecontext(ctx, repoCtx)
	if err != nil {
		return fmt.Errorf("index failed: %w", err)
	}

	fmt.Fprintf(os.Stderr, "Index complete: nodes=%d edges=%d files=%d duration=%dms\n",
		result.NodeCount, result.EdgeCount, result.FileCount, result.DurationMs)

	// Output results based on format.
	switch args.format {
	case formatJSON:
		return outputJSON(store, result, args)
	case formatSQLite:
		if err := outputSQLite(sqliteStore, result); err != nil {
			return err
		}
		return sqliteStore.Close()
	}
	return nil
}

// runMultiRepo executes multi-repo indexing.
func runMultiRepo(ctx context.Context, repos []*precontext.Context, args cliArgs, logger *zap.Logger, reg *tsmgr.Registry) error {
	// Multi-repo mode must use SQLite persistent storage (shared graph).
	sqlitePath := args.outFile
	if sqlitePath == "" {
		sqlitePath = "codeindex.sqlite"
	}
	if dir := filepath.Dir(sqlitePath); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("create output directory: %w", err)
		}
	}
	store, err := graph_sqlite.Open(sqlitePath)
	if err != nil {
		return fmt.Errorf("open sqlite store: %w", err)
	}

	// Create MultiIndexer.
	mi := indexer.NewMultiIndexer(store, reg, logger)

	// Register workspace.
	workspaceID := repos[0].Repo.WorkspaceID
	if workspaceID == "" {
		workspaceID = filepath.Base(repos[0].Repo.RootPath)
	}
	repoPrefixes := make([]string, len(repos))
	repoConfigs := make([]indexer.RepoConfig, len(repos))
	for i, r := range repos {
		repoPrefixes[i] = r.Repo.RepoPrefix
		cfg := buildConfig(args, r)
		repoConfigs[i] = indexer.RepoConfig{
			Precontext: r,
			Config:     cfg,
		}
	}
	mi.RegisterWorkspace(workspaceID, repoPrefixes)

	// Execute indexing for all repos.
	fmt.Fprintf(os.Stderr, "Indexing workspace %q with %d repos\n", workspaceID, len(repos))
	for _, r := range repos {
		fmt.Fprintf(os.Stderr, "  - %s (prefix: %s)\n", r.Repo.RootPath, r.Repo.RepoPrefix)
	}

	result, err := mi.IndexAll(ctx, repoConfigs)
	if err != nil {
		return fmt.Errorf("multi-repo index failed: %w", err)
	}

	// Merge results.
	combined := &indexer.IndexResult{}
	for _, r := range result.RepoResults {
		combined.NodeCount += r.NodeCount
		combined.EdgeCount += r.EdgeCount
		combined.FileCount += r.FileCount
		combined.EntryPointCount += r.EntryPointCount
		combined.DurationMs += r.DurationMs
	}
	combined.DurationMs = result.DurationMs

	fmt.Fprintf(os.Stderr, "Index complete: repos=%d nodes=%d edges=%d files=%d crossRepo=%d duration=%dms\n",
		len(repos), combined.NodeCount, combined.EdgeCount, combined.FileCount,
		result.CrossRepoResolved, result.DurationMs)

	// Output results.
	if err := store.CheckpointWAL(); err != nil {
		return fmt.Errorf("sqlite checkpoint: %w", err)
	}
	if err := store.Close(); err != nil {
		return fmt.Errorf("close sqlite store: %w", err)
	}
	fmt.Fprintf(os.Stderr, "SQLite database written to: %s\n", sqlitePath)
	return nil
}

// createStore creates a storage backend based on the output format.
func createStore(args cliArgs) (graph_store.Store, *graph_sqlite.Store, error) {
	switch args.format {
	case formatSQLite:
		sqlitePath := args.outFile
		if sqlitePath == "" {
			sqlitePath = "codeindex.sqlite"
		}
		if dir := filepath.Dir(sqlitePath); dir != "." && dir != "" {
			if err := os.MkdirAll(dir, 0755); err != nil {
				return nil, nil, fmt.Errorf("create output directory: %w", err)
			}
		}
		store, err := graph_sqlite.Open(sqlitePath)
		if err != nil {
			return nil, nil, fmt.Errorf("open sqlite store: %w", err)
		}
		return store, store, nil
	case formatJSON:
		return graph_memory.New(), nil, nil
	}
	return nil, nil, fmt.Errorf("unsupported format: %s", args.format)
}

// buildConfig builds the indexing configuration from CLI args and repo info.
func buildConfig(args cliArgs, repoCtx *precontext.Context) indexer.IndexConfig {
	cfg := indexer.DefaultConfig()
	cfg.MaxWorkers = args.workers
	cfg.RepoPrefix = repoCtx.Repo.RepoPrefix
	cfg.WorkspaceID = repoCtx.Repo.WorkspaceID
	cfg.EnableLSP = !args.disLSP
	cfg.EnableSCIP = !args.disSCIP
	cfg.CrashIsolation = !args.disCrash
	return cfg
}

// Compile-time reference check.
var (
	_ *graph_memory.Graph
)
