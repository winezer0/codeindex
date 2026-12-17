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
//	# Progress modes: auto/time/detail/off
//	codeindex --repo <path> --progress time
//
// Features:
//   - Auto-discovers repoPrefix (go.mod → package.json → Cargo.toml → git remote → dirname)
//   - Auto-detects workspace monorepo and expands to multi-repo mode
//   - Supports both JSON and SQLite output formats
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	flags "github.com/jessevdk/go-flags"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/indexprogress"
	"github.com/winezer0/codeindex/internal/logging"
	"github.com/winezer0/codeindex/precontext"
	"github.com/winezer0/parser/pipeline"
	"github.com/winezer0/parser/tsmgr"
	"github.com/winezer0/slogs"
)

// outputFormat defines the supported output format types.
type outputFormat string

const (
	formatJSON   outputFormat = "json"
	formatSQLite outputFormat = "sqlite"
)

// cliArgs represents the set of command-line arguments.
type cliArgs struct {
	repoPath                      string
	format                        outputFormat
	outFile                       string
	repoPrefix                    string
	workspace                     string
	workers                       int
	enableTSTypes                 bool
	enableGoAnalysis              bool
	enableLSP                     bool
	enableSCIP                    bool
	enableCrash                   bool
	disableValueFlow              bool
	enableFullValueFlow           bool
	disableStdlibCallableFallback bool
	onlyPrecise                   bool
	includeTestFiles              bool
	origins                       string
	logFile                       string
	logLevel                      string
	logFormat                     string
	progress                      progressMode
	progressPublisher             *indexprogress.Publisher
}
type cliOptions struct {
	RepoPath                      string `short:"r" long:"repo" required:"true" description:"Repository root path"`
	Format                        string `short:"o" long:"output" default:"json" choice:"json" choice:"sqlite" description:"Output format"`
	OutFile                       string `short:"f" long:"out-file" description:"Output file path; JSON defaults to codeindex.json"`
	RepoPrefix                    string `short:"p" long:"repo-prefix" description:"Repository prefix"`
	Workspace                     string `short:"w" long:"workspace" description:"Workspace ID"`
	Workers                       int    `short:"j" long:"workers" default:"0" description:"Indexing and crash-isolated parsing workers; 0 uses logical CPU count"`
	EnableTSTypes                 bool   `short:"t" long:"enable-tstypes" description:"Enable Tree-sitter language type providers"`
	EnableGoAnalysis              bool   `long:"go-analysis" description:"Enable compiler-level Go type analysis"`
	EnableSCIP                    bool   `short:"s" long:"enable-scip" description:"Enable SCIP semantic analysis"`
	EnableLSP                     bool   `short:"l" long:"enable-lsp" description:"Enable LSP semantic analysis"`
	EnableCrash                   bool   `short:"c" long:"enable-crash-isolation" description:"Enable crash-isolated parsing"`
	DisableValueFlow              bool   `short:"v" long:"disable-value-flow" description:"Disable value-flow propagation while retaining call and API flow extraction"`
	EnableFullValueFlow           bool   `long:"enable-full-value-flow" description:"Build enhanced value-flow facts into the index"`
	DisableStdlibCallableFallback bool   `long:"disable-stdlib-callable-fallback" description:"Disable standard-library callable fallback resolution"`
	OnlyPrecise                   bool   `short:"q" long:"only-precise" description:"Only include precise JSON edges"`
	IncludeTestFiles              bool   `long:"include-test-files" description:"Include test source files in the index"`
	Origins                       string `short:"g" long:"origin" description:"Comma-separated JSON edge origin allowlist"`
	LogFile                       string `long:"log-file" description:"JSON log file path; empty disables file output"`
	LogLevel                      string `long:"log-level" default:"info" choice:"debug" choice:"info" choice:"warn" choice:"error" description:"Minimum log level"`
	LogFormat                     string `long:"log-format" default:"LM" description:"Console fields: T,L,C,M or off"`
	Progress                      string `long:"progress" default:"auto" choice:"auto" choice:"time" choice:"detail" choice:"off" description:"Progress display mode"`
}

func main() {
	args, err := parseFlags(os.Args[1:])
	if err != nil {
		if flagErr, ok := err.(*flags.Error); ok && flagErr.Type == flags.ErrHelp {
			return
		}
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	if err := runIndex(context.Background(), args); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

// parseFlags parses and validates command-line arguments.
func parseFlags(values []string) (cliArgs, error) {
	var options cliOptions
	if _, err := flags.ParseArgs(&options, values); err != nil {
		return cliArgs{}, err
	}
	args := cliArgs{repoPath: options.RepoPath, format: outputFormat(options.Format), outFile: options.OutFile, repoPrefix: options.RepoPrefix, workspace: options.Workspace, workers: options.Workers, enableTSTypes: options.EnableTSTypes, enableGoAnalysis: options.EnableGoAnalysis, enableLSP: options.EnableLSP, enableSCIP: options.EnableSCIP, enableCrash: options.EnableCrash, disableValueFlow: options.DisableValueFlow, enableFullValueFlow: options.EnableFullValueFlow, disableStdlibCallableFallback: options.DisableStdlibCallableFallback, onlyPrecise: options.OnlyPrecise, includeTestFiles: options.IncludeTestFiles, origins: options.Origins, logFile: options.LogFile, logLevel: options.LogLevel, logFormat: options.LogFormat, progress: progressMode(options.Progress)}
	if args.disableValueFlow && args.enableFullValueFlow {
		return cliArgs{}, fmt.Errorf("--enable-full-value-flow requires base value-flow extraction")
	}
	switch args.format {
	case formatJSON, formatSQLite:
	default:
		return cliArgs{}, fmt.Errorf("unsupported output format %q", args.format)
	}
	// Validate that the repository path exists.
	if info, err := os.Stat(args.repoPath); err != nil {
		return cliArgs{}, fmt.Errorf("cannot access repo path %q: %w", args.repoPath, err)
	} else if !info.IsDir() {
		return cliArgs{}, fmt.Errorf("repo path %q is not a directory", args.repoPath)
	}
	return args, nil
}

// runIndex executes the indexing pipeline and outputs the results.
func runIndex(ctx context.Context, args cliArgs) (runErr error) {
	absRepo, err := filepath.Abs(args.repoPath)
	if err != nil {
		return fmt.Errorf("resolve repo path: %w", err)
	}
	managedLogger, err := slogs.NewLogger(slogs.NewConfig(args.logLevel, args.logFile, args.logFormat))
	if err != nil {
		return fmt.Errorf("create progress logger: %w", err)
	}
	defer func() { runErr = errors.Join(runErr, managedLogger.Close()) }()
	logger := managedLogger.Slog()
	progressReport := newProgressLogger(args.progress, logger).Report
	args.progressPublisher = indexprogress.NewPublisher(progressReport)
	cfg := buildConfig(args, &precontext.Context{}, logger)
	preScan := args.progressPublisher.Start(indexprogress.PhaseDiscovery, indexprogress.OperationScanRepositoryLayout, indexprogress.UnitOperations, 1, 0)
	exclusions := cfg.ExclusionSpec()
	layout := precontext.ScanLayoutContext(ctx, precontext.ScanInput{
		RootPath:    absRepo,
		RepoPrefix:  args.repoPrefix,
		WorkspaceID: args.workspace,
		Exclusions:  &exclusions,
	})
	var scanErr error
	if len(layout.Errors) > 0 {
		scanErr = errors.Join(layout.Errors...)
	} else if len(layout.Repos) == 0 {
		scanErr = errors.New("scan precontext: no repositories discovered")
	}
	preScan.Finish(scanErr, 1)
	if len(layout.Repos) == 0 {
		if len(layout.Errors) > 0 {
			return fmt.Errorf("scan precontext: %w", layout.Errors[0])
		}
		return fmt.Errorf("scan precontext: no repositories discovered")
	}
	// Create language extractor registry.
	reg := tsmgr.NewRegistry()
	reg.RegisterAllWithOptions(parserExtractOptions(args))
	defer reg.Close()
	repos := layout.Repos
	if len(repos) == 1 {
		// Single-repo mode.
		return runSingleRepo(ctx, repos[0], args, logger, reg)
	}
	// Multi-repo mode (workspace monorepo).
	return runMultiRepo(ctx, repos, args, logger, reg)
}

// runSingleRepo executes single-repo indexing.
func runSingleRepo(ctx context.Context, repoCtx *precontext.Context, args cliArgs, logger *slog.Logger, reg *tsmgr.Registry) (err error) {
	logger = logging.Normalize(logger)
	cfg := buildConfig(args, repoCtx, logger)
	// Select storage backend based on output format.
	store, sqliteStore, err := createStore(args)
	if err != nil {
		return err
	}
	if sqliteStore != nil {
		defer func() { err = errors.Join(err, sqliteStore.Close()) }()
	}
	// Create indexer.
	idx, err := indexer.New(store, reg, cfg, logger)
	if err != nil {
		return fmt.Errorf("create indexer: %w", err)
	}
	defer func() { err = errors.Join(err, idx.Close()) }()
	// Execute indexing.
	logger.InfoContext(ctx, "index started", slog.String("repository", repoCtx.Repo.RootPath), slog.String("repo_prefix", repoCtx.Repo.RepoPrefix), slog.String("workspace", repoCtx.Repo.WorkspaceID))
	if repoCtx.Repo.WorkspaceID != "" {
		logger.DebugContext(ctx, "index workspace selected", slog.String("workspace", repoCtx.Repo.WorkspaceID))
	}
	result, err := idx.IndexPrecontext(ctx, repoCtx)
	if err != nil {
		return fmt.Errorf("index failed: %w", err)
	}
	logger.InfoContext(ctx, "index complete", slog.Int("nodes", result.NodeCount), slog.Int("edges", result.EdgeCount), slog.Int("files", result.FileCount), slog.Int64("duration_ms", result.DurationMs))
	if err := idx.Close(); err != nil {
		return err
	}
	// Output results based on format.
	switch args.format {
	case formatJSON:
		return outputJSON(store, result, args, logger)
	case formatSQLite:
		if err := outputSQLite(ctx, sqliteStore, result, logger); err != nil {
			return err
		}
		return sqliteStore.Close()
	}
	return nil
}

// runMultiRepo executes multi-repo indexing.
func runMultiRepo(ctx context.Context, repos []*precontext.Context, args cliArgs, logger *slog.Logger, reg *tsmgr.Registry) (err error) {
	logger = logging.Normalize(logger)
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
	if err := resetSQLiteOutput(sqlitePath); err != nil {
		return err
	}
	store, err := graph_sqlite.OpenNewPrivateWithOptions(sqlitePath, graph_sqlite.OpenOptions{})
	if err != nil {
		return fmt.Errorf("open sqlite store: %w", err)
	}
	defer func() { err = errors.Join(err, store.Close()) }()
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
		cfg := buildConfig(args, r, logger)
		repoConfigs[i] = indexer.RepoConfig{
			Precontext: r,
			Config:     cfg,
		}
	}
	mi.RegisterWorkspace(workspaceID, repoPrefixes)
	// Execute indexing for all repos.
	logger.InfoContext(ctx, "workspace index started", slog.String("workspace", workspaceID), slog.Int("repos", len(repos)))
	for _, r := range repos {
		logger.DebugContext(ctx, "workspace repository selected", slog.String("repository", r.Repo.RootPath), slog.String("repo_prefix", r.Repo.RepoPrefix))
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
		combined.DurationMs += r.DurationMs
	}
	combined.DurationMs = result.DurationMs
	logger.InfoContext(ctx, "workspace index complete", slog.Int("repos", len(repos)), slog.Int("nodes", combined.NodeCount), slog.Int("edges", combined.EdgeCount), slog.Int("files", combined.FileCount), slog.Int("cross_repo", result.CrossRepoResolved), slog.Int64("duration_ms", result.DurationMs))
	// Output results.
	if err := store.Seal(ctx); err != nil {
		return fmt.Errorf("sqlite checkpoint: %w", err)
	}
	if err := store.Close(); err != nil {
		return fmt.Errorf("close sqlite store: %w", err)
	}
	logger.InfoContext(ctx, "sqlite database written", slog.String("path", sqlitePath))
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
		if err := resetSQLiteOutput(sqlitePath); err != nil {
			return nil, nil, err
		}
		store, err := graph_sqlite.OpenNewPrivateWithOptions(sqlitePath, graph_sqlite.OpenOptions{})
		if err != nil {
			return nil, nil, fmt.Errorf("open sqlite store: %w", err)
		}
		return store, store, nil
	case formatJSON:
		return graph_memory.New(), nil, nil
	}
	return nil, nil, fmt.Errorf("unsupported format: %s", args.format)
}

// resetSQLiteOutput removes the previous SQLite database and its WAL sidecars before indexing.
func resetSQLiteOutput(path string) error {
	for _, target := range []string{path, path + "-wal", path + "-shm"} {
		if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove previous sqlite output %q: %w", target, err)
		}
	}
	return nil
}

// buildConfig builds the indexing configuration from CLI args and repo info.
func buildConfig(args cliArgs, repoCtx *precontext.Context, loggers ...*slog.Logger) indexer.IndexConfig {
	cfg := indexer.DefaultConfig()
	cfg.MaxWorkers = args.workers
	cfg.RepoPrefix = repoCtx.Repo.RepoPrefix
	cfg.WorkspaceID = repoCtx.Repo.WorkspaceID
	cfg.EnableLSP = args.enableLSP
	cfg.EnableSCIP = args.enableSCIP
	cfg.EnableTSTypes = args.enableTSTypes
	cfg.EnableGoAnalysis = args.enableGoAnalysis
	cfg.EnableStdlibCallableFallback = !args.disableStdlibCallableFallback
	cfg.EnableSemanticPhase = args.enableTSTypes || args.enableGoAnalysis || args.enableLSP || args.enableSCIP
	cfg.CrashIsolation = args.enableCrash
	cfg.DisableValueFlow = args.disableValueFlow
	cfg.ExcludeTests = !args.includeTestFiles
	cfg.ParserOptions = parserExtractOptions(args)
	if args.progressPublisher != nil {
		cfg.ProgressPublisher = args.progressPublisher
	} else {
		cfg.Progress = newProgressLogger(args.progress, loggers...).Report
	}
	return cfg
}
func parserExtractOptions(args cliArgs) pipeline.ExtractOptions {
	if !args.disableValueFlow {
		if args.enableFullValueFlow {
			return indexer.FullValueFlowBuildOptions()
		}
		return pipeline.ExtractOptions{}
	}
	return pipeline.ExtractOptions{DisabledStages: map[pipeline.StageID]bool{
		pipeline.StageFullValueFlow: true,
	}}
}

// Compile-time reference check.
var (
	_ *graph_memory.Graph
)
