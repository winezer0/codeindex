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
	"fmt"
	"os"
	"path/filepath"
	"time"

	flags "github.com/jessevdk/go-flags"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/precontext"
	"github.com/winezer0/parser/pipeline"
	"github.com/winezer0/parser/tsmgr"
	"github.com/winezer0/zaplogs"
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
	enableTSTypes      bool
	enableLSP          bool
	enableSCIP         bool
	enableCrash        bool
	disableValueFlow   bool
	minConfidence      float64
	includeSpeculative bool
	onlyPrecise        bool
	includeTestFiles   bool
	origins            string
	tiers              string
	logFile            string
	logLevel           string
	logFormat          string
	progress           progressMode
}

type cliOptions struct {
	RepoPath           string  `short:"r" long:"repo" required:"true" description:"Repository root path"`
	Format             string  `short:"o" long:"output" default:"json" choice:"json" choice:"sqlite" description:"Output format"`
	OutFile            string  `short:"f" long:"out-file" description:"Output file path; JSON defaults to codeindex.json"`
	RepoPrefix         string  `short:"p" long:"repo-prefix" description:"Repository prefix"`
	Workspace          string  `short:"w" long:"workspace" description:"Workspace ID"`
	Workers            int     `short:"j" long:"workers" default:"0" description:"Indexing and crash-isolated parsing workers; 0 uses logical CPU count"`
	EnableTSTypes      bool    `short:"t" long:"enable-tstypes" description:"Enable TypeScript type semantic analysis"`
	EnableSCIP         bool    `short:"s" long:"enable-scip" description:"Enable SCIP semantic analysis"`
	EnableLSP          bool    `short:"l" long:"enable-lsp" description:"Enable LSP semantic analysis"`
	EnableCrash        bool    `short:"c" long:"enable-crash-isolation" description:"Enable crash-isolated parsing"`
	DisableValueFlow   bool    `short:"v" long:"disable-value-flow" description:"Disable value-flow propagation while retaining call and API flow extraction"`
	MinConfidence      float64 `short:"m" long:"min-confidence" description:"Minimum JSON edge confidence"`
	IncludeSpeculative bool    `short:"i" long:"include-speculative" description:"Include speculative JSON edges"`
	OnlyPrecise        bool    `short:"q" long:"only-precise" description:"Only include precise JSON edges"`
	IncludeTestFiles   bool    `long:"include-test-files" description:"Include test source files in the index"`
	Origins            string  `short:"g" long:"origin" description:"Comma-separated JSON edge origin allowlist"`
	Tiers              string  `short:"k" long:"tier" description:"Comma-separated JSON edge tier allowlist"`
	LogFile            string  `long:"log-file" description:"JSON log file path; empty disables file output"`
	LogLevel           string  `long:"log-level" default:"info" choice:"debug" choice:"info" choice:"warn" choice:"error" description:"Minimum log level"`
	LogFormat          string  `long:"log-format" default:"LM" description:"Console fields: T,L,C,M or off"`
	Progress           string  `long:"progress" default:"auto" choice:"auto" choice:"time" choice:"detail" choice:"off" description:"Progress display mode"`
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
	args := cliArgs{repoPath: options.RepoPath, format: outputFormat(options.Format), outFile: options.OutFile, repoPrefix: options.RepoPrefix, workspace: options.Workspace, workers: options.Workers, enableTSTypes: options.EnableTSTypes, enableLSP: options.EnableLSP, enableSCIP: options.EnableSCIP, enableCrash: options.EnableCrash, disableValueFlow: options.DisableValueFlow, minConfidence: options.MinConfidence, includeSpeculative: options.IncludeSpeculative, onlyPrecise: options.OnlyPrecise, includeTestFiles: options.IncludeTestFiles, origins: options.Origins, tiers: options.Tiers, logFile: options.LogFile, logLevel: options.LogLevel, logFormat: options.LogFormat, progress: progressMode(options.Progress)}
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
func runIndex(ctx context.Context, args cliArgs) error {
	absRepo, err := filepath.Abs(args.repoPath)
	if err != nil {
		return fmt.Errorf("resolve repo path: %w", err)
	}

	if err := zaplogs.NewDefaultLogger(args.logLevel, args.logFile, args.logFormat); err != nil {
		return fmt.Errorf("create progress logger: %w", err)
	}
	defer zaplogs.Sync()

	logger := zaplogs.DefaultZapLogger()
	progressReport := newProgressLogger(args.progress).Report
	phaseStarted := time.Now()
	layout := precontext.ScanLayout(precontext.ScanInput{
		RootPath:    absRepo,
		RepoPrefix:  args.repoPrefix,
		WorkspaceID: args.workspace,
	})
	progressReport(indexer.IndexProgress{Phase: "phase0_pre_scan", Completed: 1, Total: 1, Elapsed: time.Since(phaseStarted)})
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
	zaplogs.Infof("index started repository=%s repo_prefix=%s workspace=%s", repoCtx.Repo.RootPath, repoCtx.Repo.RepoPrefix, repoCtx.Repo.WorkspaceID)
	if repoCtx.Repo.WorkspaceID != "" {
		logger.Debug("index workspace selected", zap.String("workspace", repoCtx.Repo.WorkspaceID))
	}

	result, err := idx.IndexPrecontext(ctx, repoCtx)
	if err != nil {
		return fmt.Errorf("index failed: %w", err)
	}

	zaplogs.Infof("index complete nodes=%d edges=%d files=%d duration_ms=%d",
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
	if err := resetSQLiteOutput(sqlitePath); err != nil {
		return err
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
	zaplogs.Infof("workspace index started workspace=%s repos=%d", workspaceID, len(repos))
	for _, r := range repos {
		logger.Debug("workspace repository selected", zap.String("repository", r.Repo.RootPath), zap.String("repo_prefix", r.Repo.RepoPrefix))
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

	zaplogs.Infof("workspace index complete repos=%d nodes=%d edges=%d files=%d cross_repo=%d duration_ms=%d",
		len(repos), combined.NodeCount, combined.EdgeCount, combined.FileCount,
		result.CrossRepoResolved, result.DurationMs)

	// Output results.
	if err := store.CheckpointWAL(); err != nil {
		return fmt.Errorf("sqlite checkpoint: %w", err)
	}
	if err := store.Close(); err != nil {
		return fmt.Errorf("close sqlite store: %w", err)
	}
	zaplogs.Infof("sqlite database written path=%s", sqlitePath)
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
func buildConfig(args cliArgs, repoCtx *precontext.Context) indexer.IndexConfig {
	cfg := indexer.DefaultConfig()
	cfg.MaxWorkers = args.workers
	cfg.RepoPrefix = repoCtx.Repo.RepoPrefix
	cfg.WorkspaceID = repoCtx.Repo.WorkspaceID
	cfg.EnableLSP = args.enableLSP
	cfg.EnableSCIP = args.enableSCIP
	cfg.EnableTSTypes = args.enableTSTypes
	cfg.DisableSemanticEnrichment = !args.enableTSTypes && !args.enableLSP && !args.enableSCIP
	cfg.CrashIsolation = args.enableCrash
	cfg.DisableValueFlow = args.disableValueFlow
	cfg.ExcludeTests = !args.includeTestFiles
	cfg.ParserOptions = parserExtractOptions(args)
	cfg.Progress = newProgressLogger(args.progress).Report
	return cfg
}

func parserExtractOptions(args cliArgs) pipeline.ExtractOptions {
	if !args.disableValueFlow {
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
