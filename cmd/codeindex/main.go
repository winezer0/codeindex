// Package main 是 codeindex 的命令行入口工具。
//
// 用法：
//
//	# 单仓库模式（自动发现 repoPrefix）
//	codeindex --repo <path> --output json --out-file result.json
//
//	# 显式指定 repoPrefix（覆盖自动发现）
//	codeindex --repo <path> --repo-prefix my-org/my-repo --output json
//
//	# SQLite 持久化输出
//	codeindex --repo <path> --output sqlite --out-file result.sqlite
//
// 功能：
//   - 自动发现 repoPrefix（git remote → go.mod → package.json → dirname）
//   - 自动检测 workspace monorepo 并展开为多仓库模式
//   - 支持 JSON 和 SQLite 两种输出格式
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer3"
	"github.com/winezer0/codeindex/precontext/repodetect"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/tsmgr"
	"go.uber.org/zap"
)

// outputFormat 定义支持的输出格式类型。
type outputFormat string

const (
	formatJSON   outputFormat = "json"
	formatSQLite outputFormat = "sqlite"
)

// cliArgs 命令行参数集合。
type cliArgs struct {
	repoPath   string
	format     outputFormat
	outFile    string
	repoPrefix string
	workspace  string
	workers    int
	disLSP     bool // --dis-lsp 时禁用 LSP
	disSCIP    bool // --dis-scip 时禁用 SCIP
	disCrash   bool // --dis-crash 时禁用崩溃隔离
}

// indexOutput JSON 输出的顶层结构。
type indexOutput struct {
	Summary indexSummary `json:"summary"`
	Nodes   []nodeOutput `json:"nodes"`
	Edges   []edgeOutput `json:"edges"`
}

// indexSummary 索引结果摘要。
type indexSummary struct {
	RepoPrefix      string `json:"repo_prefix,omitempty"`
	NodeCount       int    `json:"node_count"`
	EdgeCount       int    `json:"edge_count"`
	FileCount       int    `json:"file_count"`
	EntryPointCount int    `json:"entry_point_count,omitempty"`
	DurationMs      int64  `json:"duration_ms"`
	IndexedAt       string `json:"indexed_at"`
}

// nodeOutput 节点的 JSON 序列化格式（tag 与 basetypes.Node 一致）。
type nodeOutput struct {
	ID          string         `json:"id"`
	Kind        string         `json:"kind"`
	Name        string         `json:"name"`
	QualName    string         `json:"qual_name,omitempty"`
	FilePath    string         `json:"file_path"`
	StartLine   int            `json:"start_line"`
	StartCol    int            `json:"start_col,omitempty"`
	EndLine     int            `json:"end_line,omitempty"`
	EndCol      int            `json:"end_col,omitempty"`
	Language    string         `json:"language"`
	PkgName     string         `json:"pkg_name,omitempty"`
	TypeName    string         `json:"type_name,omitempty"`
	RepoPrefix  string         `json:"repo_prefix,omitempty"`
	WorkspaceID string         `json:"workspace_id,omitempty"`
	ProjectID   string         `json:"project_id,omitempty"`
	Meta        map[string]any `json:"meta,omitempty"`
}

// edgeOutput 边的 JSON 序列化格式（tag 与 basetypes.Edge 一致）。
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

func main() {
	args := parseFlags()

	if err := runIndex(context.Background(), args); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

// parseFlags 解析并校验命令行参数。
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

	// 校验仓库路径存在
	if info, err := os.Stat(args.repoPath); err != nil {
		fmt.Fprintf(os.Stderr, "Error: cannot access repo path %q: %v\n", args.repoPath, err)
		os.Exit(1)
	} else if !info.IsDir() {
		fmt.Fprintf(os.Stderr, "Error: repo path %q is not a directory\n", args.repoPath)
		os.Exit(1)
	}

	return args
}

// runIndex 执行索引流程并输出结果。
func runIndex(ctx context.Context, args cliArgs) error {
	absRepo, err := filepath.Abs(args.repoPath)
	if err != nil {
		return fmt.Errorf("resolve repo path: %w", err)
	}

	// 自动发现仓库布局
	detectResult, err := repodetect.DetectMultiRepos(absRepo)
	if err != nil {
		return fmt.Errorf("detect repo layout: %w", err)
	}

	// 如果用户显式传入了 repoPrefix，覆盖自动发现的结果
	if args.repoPrefix != "" {
		for i := range detectResult.Repos {
			detectResult.Repos[i].RepoPrefix = args.repoPrefix
		}
	}

	// 如果用户显式传入了 workspace，覆盖自动发现的结果
	if args.workspace != "" {
		for i := range detectResult.Repos {
			detectResult.Repos[i].WorkspaceID = args.workspace
		}
	}

	// 创建日志记录器
	logger := zap.NewNop()

	// 创建语言提取器注册表
	reg := tsmgr.NewRegistry()
	reg.RegisterAll()

	repos := detectResult.Repos

	if len(repos) == 1 {
		// 单仓库模式
		return runSingleRepo(ctx, repos[0], args, logger, reg)
	}

	// 多仓库模式（workspace monorepo）
	return runMultiRepo(ctx, repos, args, logger, reg)
}

// runSingleRepo 执行单仓库索引。
func runSingleRepo(ctx context.Context, repo repodetect.RepoInfo, args cliArgs, logger *zap.Logger, reg *tsmgr.Registry) error {
	cfg := buildConfig(args, repo)

	// 根据输出格式选择存储后端
	store, sqliteStore, err := createStore(args)
	if err != nil {
		return err
	}

	// 创建索引器
	idx, err := indexer3.New(store, reg, cfg, logger)
	if err != nil {
		return fmt.Errorf("create indexer: %w", err)
	}
	defer idx.Close()

	// 执行索引
	fmt.Fprintf(os.Stderr, "Indexing repository: %s\n", repo.RootPath)
	fmt.Fprintf(os.Stderr, "  repo-prefix: %s", repo.RepoPrefix)
	if repo.WorkspaceID != "" {
		fmt.Fprintf(os.Stderr, "  workspace: %s", repo.WorkspaceID)
	}
	fmt.Fprintln(os.Stderr)

	result, err := idx.IndexCtx(ctx, repo.RootPath)
	if err != nil {
		return fmt.Errorf("index failed: %w", err)
	}

	fmt.Fprintf(os.Stderr, "Index complete: nodes=%d edges=%d files=%d duration=%dms\n",
		result.NodeCount, result.EdgeCount, result.FileCount, result.DurationMs)

	// 根据格式输出结果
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

// runMultiRepo 执行多仓库索引（workspace monorepo）。
func runMultiRepo(ctx context.Context, repos []repodetect.RepoInfo, args cliArgs, logger *zap.Logger, reg *tsmgr.Registry) error {
	// 多仓库模式必须使用 SQLite 持久化存储（共享图）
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

	// 创建 MultiIndexer
	mi := indexer3.NewMultiIndexer(store, reg, logger)

	// 注册 workspace
	workspaceID := repos[0].WorkspaceID
	if workspaceID == "" {
		workspaceID = filepath.Base(repos[0].RootPath)
	}
	repoPrefixes := make([]string, len(repos))
	repoConfigs := make([]indexer3.RepoConfig, len(repos))
	for i, r := range repos {
		repoPrefixes[i] = r.RepoPrefix
		cfg := buildConfig(args, r)
		repoConfigs[i] = indexer3.RepoConfig{
			RootPath:    r.RootPath,
			RepoPrefix:  r.RepoPrefix,
			WorkspaceID: workspaceID,
			Config:      cfg,
		}
	}
	mi.RegisterWorkspace(workspaceID, repoPrefixes)

	// 执行所有仓库索引
	fmt.Fprintf(os.Stderr, "Indexing workspace %q with %d repos\n", workspaceID, len(repos))
	for _, r := range repos {
		fmt.Fprintf(os.Stderr, "  - %s (prefix: %s)\n", r.RootPath, r.RepoPrefix)
	}

	result, err := mi.IndexAll(ctx, repoConfigs)
	if err != nil {
		return fmt.Errorf("multi-repo index failed: %w", err)
	}

	// 合并结果
	combined := &indexer3.IndexResult{}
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

	// 输出结果
	if err := store.CheckpointWAL(); err != nil {
		return fmt.Errorf("sqlite checkpoint: %w", err)
	}
	if err := store.Close(); err != nil {
		return fmt.Errorf("close sqlite store: %w", err)
	}
	fmt.Fprintf(os.Stderr, "SQLite database written to: %s\n", sqlitePath)
	return nil
}

// createStore 根据输出格式创建存储后端。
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

// buildConfig 根据命令行参数和仓库信息构建索引器配置。
func buildConfig(args cliArgs, repo repodetect.RepoInfo) indexer3.IndexConfig {
	cfg := indexer3.DefaultConfig()
	cfg.MaxWorkers = args.workers
	cfg.RepoPrefix = repo.RepoPrefix
	cfg.WorkspaceID = repo.WorkspaceID
	cfg.EnableLSP = !args.disLSP
	cfg.EnableSCIP = !args.disSCIP
	cfg.CrashIsolation = !args.disCrash
	return cfg
}

// outputJSON 将索引结果序列化为 JSON 并输出。
func outputJSON(store graph_store.Store, result *indexer3.IndexResult, args cliArgs) error {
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

	// 收集所有节点
	nodes := store.AllNodes()
	out.Nodes = make([]nodeOutput, 0, len(nodes))
	for _, n := range nodes {
		if n == nil {
			continue
		}
		out.Nodes = append(out.Nodes, nodeOutput{
			ID:          n.ID,
			Kind:        string(n.Kind),
			Name:        n.Name,
			QualName:    n.QualName,
			FilePath:    n.FilePath,
			StartLine:   n.StartLine,
			StartCol:    n.StartCol,
			EndLine:     n.EndLine,
			EndCol:      n.EndCol,
			Language:    n.Language,
			PkgName:     n.PkgName,
			TypeName:    n.TypeName,
			RepoPrefix:  n.RepoPrefix,
			WorkspaceID: n.WorkspaceID,
			ProjectID:   n.ProjectID,
			Meta:        n.Meta,
		})
	}

	// 收集所有边
	edges := store.AllEdges()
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
			Tier:            e.Tier,
			CrossRepo:       e.CrossRepo,
			Context:         e.Context,
			ReturnUsage:     e.ReturnUsage,
			Alias:           e.Alias,
			Meta:            e.Meta,
		})
	}

	// 序列化
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal JSON: %w", err)
	}

	// 输出
	if args.outFile == "" || args.outFile == "-" {
		fmt.Println(string(data))
		return nil
	}

	if dir := filepath.Dir(args.outFile); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("create output directory: %w", err)
		}
	}

	if err := os.WriteFile(args.outFile, data, 0644); err != nil {
		return fmt.Errorf("write output file: %w", err)
	}
	fmt.Fprintf(os.Stderr, "JSON output written to: %s\n", args.outFile)
	return nil
}

// outputSQLite 将 SQLite 结果输出（数据已持久化到数据库文件）。
func outputSQLite(store *graph_sqlite.Store, result *indexer3.IndexResult) error {
	if err := store.CheckpointWAL(); err != nil {
		return fmt.Errorf("sqlite checkpoint: %w", err)
	}
	fmt.Fprintf(os.Stderr, "SQLite database written. nodes=%d edges=%d files=%d\n",
		result.NodeCount, result.EdgeCount, result.FileCount)
	return nil
}

// 编译期引用检查。
var (
	_ = basetypes.KindFile
	_ *graph_memory.Graph
)
