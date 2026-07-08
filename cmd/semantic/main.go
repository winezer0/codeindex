package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/parser/tsmgr"
	"github.com/winezer0/codeindex/semantic/semmgr"
	"go.uber.org/zap"
)

// =============================================================================
// 数据结构
// =============================================================================

// DirResult 单个子目录的完整分析结果
type DirResult struct {
	Directory     string           `json:"directory"`
	ParserOnly    *StageResult     `json:"parser_only"`
	WithSemantic  *StageResult     `json:"with_semantic"`
	Contribution  *SemanticContrib `json:"semantic_contribution"`
	DurationTotal string           `json:"duration_total"`
}

// StageResult 单次分析阶段结果
type StageResult struct {
	Files       int    `json:"files"`
	Nodes       int    `json:"nodes"`
	Edges       int    `json:"edges"`
	FailedFiles int    `json:"failed_files"`
	Duration    string `json:"duration"`
}

// SemanticContrib 语义阶段独立贡献
type SemanticContrib struct {
	DeltaNodes    int     `json:"delta_nodes"`
	DeltaEdges    int     `json:"delta_edges"`
	NodeGrowthPct float64 `json:"node_growth_pct"`
	EdgeGrowthPct float64 `json:"edge_growth_pct"`
	ProviderStats string  `json:"provider_stats_summary"`
}

// GlobalReport 全局汇总报告
type GlobalReport struct {
	TotalDirs     int          `json:"total_dirs"`
	TotalDuration string       `json:"total_duration"`
	DirResults    []DirResult  `json:"dir_results"`
	Summary       SummaryStats `json:"summary"`
}

// SummaryStats 汇总统计
type SummaryStats struct {
	TotalParserNodes   int     `json:"total_parser_nodes"`
	TotalParserEdges   int     `json:"total_parser_edges"`
	TotalSemanticNodes int     `json:"total_semantic_nodes"`
	TotalSemanticEdges int     `json:"total_semantic_edges"`
	AvgNodeGrowthPct   float64 `json:"avg_node_growth_pct"`
	AvgEdgeGrowthPct   float64 `json:"avg_edge_growth_pct"`
	TotalDeltaNodes    int     `json:"total_delta_nodes"`
	TotalDeltaEdges    int     `json:"total_delta_edges"`
}

func main() {
	fmt.Println("=== Semantic Comparison Tool ===")
	fmt.Println("对比 parser-only 与 parser+semantic 对 vulndemo 各子目录的贡献")
	fmt.Println()

	logger, _ := zap.NewDevelopment()
	defer logger.Sync()

	vulndemoRoot := "vulndemo"
	if _, err := os.Stat(vulndemoRoot); os.IsNotExist(err) {
		fmt.Printf("vulndemo 目录不存在: %s\n", vulndemoRoot)
		os.Exit(1)
	}

	subDirs, err := getSubDirectories(vulndemoRoot)
	if err != nil {
		fmt.Printf("获取子目录失败: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("找到 %d 个子目录\n\n", len(subDirs))

	outputDir := "semantic-results"
	os.MkdirAll(outputDir, 0755)

	// 预创建 parser-only 注册表（所有目录复用同一语言检测）
	reg := tsmgr.NewRegistry()
	reg.RegisterAll()

	globalStart := time.Now()
	var dirResults []DirResult

	for _, subDir := range subDirs {
		absRoot, _ := filepath.Abs(filepath.Join(vulndemoRoot, subDir))
		fmt.Printf("=== %s ===\n", subDir)

		dr := analyzeDirectory(absRoot, subDir, reg, logger)
		dirResults = append(dirResults, dr)

		// 每个目录独立输出 JSON
		jsonPath := filepath.Join(outputDir, subDir+"-result.json")
		saveJSON(jsonPath, dr)

		fmt.Printf("  Parser-only:  %d files, %d nodes, %d edges (%s)\n",
			dr.ParserOnly.Files, dr.ParserOnly.Nodes, dr.ParserOnly.Edges, dr.ParserOnly.Duration)
		fmt.Printf("  + Semantic:   %d files, %d nodes, %d edges (%s)\n",
			dr.WithSemantic.Files, dr.WithSemantic.Nodes, dr.WithSemantic.Edges, dr.WithSemantic.Duration)
		fmt.Printf("  Contribution: +%d nodes (%.1f%%), +%d edges (%.1f%%)\n",
			dr.Contribution.DeltaNodes, dr.Contribution.NodeGrowthPct,
			dr.Contribution.DeltaEdges, dr.Contribution.EdgeGrowthPct)
		fmt.Println()
	}

	// 汇总报告
	report := buildGlobalReport(dirResults, globalStart)
	reportPath := filepath.Join(outputDir, "global-report.json")
	saveJSON(reportPath, report)

	printSummary(report, outputDir)
}

// analyzeDirectory 对单个目录执行 parser-only 和 parser+semantic 两次分析
func analyzeDirectory(absRoot string, dirName string, reg *tsmgr.Registry, logger *zap.Logger) DirResult {
	dr := DirResult{Directory: dirName}
	initStart := time.Now()

	// ── 阶段 1: Parser-only（纯 tree-sitter 解析） ──
	fmt.Printf("  [1/5] Parsing files (parser-only)...")
	poStart := time.Now()
	poFileCount, poNodes, poEdges, poFailed := parseDirectory(reg, absRoot)
	fmt.Printf(" done (%d files, %d nodes, %d edges, %s)\n",
		poFileCount, poNodes, poEdges, time.Since(poStart).Round(time.Millisecond))
	dr.ParserOnly = &StageResult{
		Files:       poFileCount,
		Nodes:       poNodes,
		Edges:       poEdges,
		FailedFiles: poFailed,
		Duration:    time.Since(poStart).Round(time.Millisecond).String(),
	}

	// ── 阶段 2: Parser + Semantic ──
	smStart := time.Now()

	// 2a. 解析到 graph
	fmt.Printf("  [2/5] Parsing files into graph...")
	smGraph := graph_memory.New()
	smFileCount, smFailed := parseIntoGraph(reg, absRoot, smGraph)
	baseNodes := len(smGraph.AllNodes())
	baseEdges := len(smGraph.AllEdges())
	fmt.Printf(" done (%d files, %d nodes, %d edges)\n", smFileCount, baseNodes, baseEdges)

	// 2b. 构建语义管理器（注册 Provider）
	fmt.Printf("  [3/5] Building semantic manager...")
	mgrStart := time.Now()
	mgr := buildSemanticManager(logger)
	fmt.Printf(" done (%s)\n", time.Since(mgrStart).Round(time.Millisecond))

	// 输出预执行 Provider 状态
	printProviderStatus(mgr, true)

	// 2c. 执行语义增强（可能阻塞）
	if mgr != nil && mgr.Enabled() {
		fmt.Printf("  [4/5] Running EnrichAll (this may block on LSP/SCIP)...\n")
		roots := map[string]string{"": absRoot}
		t4 := time.Now()
		results, err := mgr.EnrichAll(smGraph, roots)
		if err != nil {
			logger.Warn("semantic enrichment failed", zap.Error(err))
			fmt.Printf("         EnrichAll error: %v\n", err)
		}
		fmt.Printf("         EnrichAll done (%s, %d providers returned)\n",
			time.Since(t4).Round(time.Millisecond), len(results))
		printProviderStatus(mgr, false)
		_ = results
	} else {
		fmt.Printf("  [4/5] Semantic manager disabled or nil, skipping EnrichAll\n")
	}

	// 2d. 统计
	fmt.Printf("  [5/5] Finalizing...")
	mgr.Close()

	finalNodes := len(smGraph.AllNodes())
	finalEdges := len(smGraph.AllEdges())
	fmt.Printf(" done\n")

	dr.WithSemantic = &StageResult{
		Files:       smFileCount,
		Nodes:       finalNodes,
		Edges:       finalEdges,
		FailedFiles: smFailed,
		Duration:    time.Since(smStart).Round(time.Millisecond).String(),
	}

	// ── 语义贡献计算 ──
	deltaNodes := finalNodes - baseNodes
	deltaEdges := finalEdges - baseEdges

	nodeGrowth := 0.0
	if baseNodes > 0 {
		nodeGrowth = float64(deltaNodes) / float64(baseNodes) * 100
	}
	edgeGrowth := 0.0
	if baseEdges > 0 {
		edgeGrowth = float64(deltaEdges) / float64(baseEdges) * 100
	}

	dr.Contribution = &SemanticContrib{
		DeltaNodes:    deltaNodes,
		DeltaEdges:    deltaEdges,
		NodeGrowthPct: nodeGrowth,
		EdgeGrowthPct: edgeGrowth,
	}

	dr.DurationTotal = time.Since(initStart).Round(time.Millisecond).String()
	return dr
}

// parseDirectory 遍历目录，解析所有支持的文件，返回 (文件数, 节点数, 边数, 失败数)。
// 不计入 graph，仅做统计。
func parseDirectory(reg *tsmgr.Registry, absRoot string) (files, nodes, edges, failed int) {
	err := filepath.Walk(absRoot, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(absRoot, path)
		lang, ok := reg.DetectLanguage(rel)
		if !ok {
			return nil
		}
		ext, ok := reg.GetByLanguage(lang)
		if !ok {
			return nil
		}
		files++
		src, err := os.ReadFile(path)
		if err != nil {
			failed++
			return nil
		}
		res, err := ext.Extract(rel, src)
		if err != nil {
			failed++
			return nil
		}
		nodes += len(res.Nodes)
		edges += len(res.Edges)
		return nil
	})
	if err != nil {
		return files, nodes, edges, failed
	}
	return
}

// parseIntoGraph 遍历目录解析文件，将节点和边写入图存储。返回 (文件数, 失败数)。
func parseIntoGraph(reg *tsmgr.Registry, absRoot string, g graph_store.Store) (files, failed int) {
	_ = filepath.Walk(absRoot, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(absRoot, path)
		lang, ok := reg.DetectLanguage(rel)
		if !ok {
			return nil
		}
		ext, ok := reg.GetByLanguage(lang)
		if !ok {
			return nil
		}
		files++
		src, err := os.ReadFile(path)
		if err != nil {
			failed++
			return nil
		}
		res, err := ext.Extract(rel, src)
		if err != nil {
			failed++
			return nil
		}
		g.AddBatch(res.Nodes, res.Edges)
		return nil
	})
	return
}

// buildSemanticManager 创建并初始化语义管理器，注册内置 Provider。
func buildSemanticManager(logger *zap.Logger) *semmgr.Manager {
	mgr := semmgr.NewManager(semmgr.DefaultConfig(), logger)
	mgr.RegisterBuiltinProviders()
	return mgr
}

// getSubDirectories 获取指定目录下的所有子目录
func getSubDirectories(root string) ([]string, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, fmt.Errorf("failed to read directory %s: %v", root, err)
	}
	var subDirs []string
	for _, entry := range entries {
		if entry.IsDir() {
			subDirs = append(subDirs, entry.Name())
		}
	}
	return subDirs, nil
}

// buildGlobalReport 构建全局汇总报告
func buildGlobalReport(results []DirResult, startTime time.Time) GlobalReport {
	report := GlobalReport{
		TotalDirs:     len(results),
		TotalDuration: time.Since(startTime).Round(time.Millisecond).String(),
		DirResults:    results,
	}

	var totalPoNodes, totalPoEdges, totalSmNodes, totalSmEdges int
	var totalDeltaNodes, totalDeltaEdges int

	for _, dr := range results {
		if dr.ParserOnly != nil {
			totalPoNodes += dr.ParserOnly.Nodes
			totalPoEdges += dr.ParserOnly.Edges
		}
		if dr.WithSemantic != nil {
			totalSmNodes += dr.WithSemantic.Nodes
			totalSmEdges += dr.WithSemantic.Edges
		}
		if dr.Contribution != nil {
			totalDeltaNodes += dr.Contribution.DeltaNodes
			totalDeltaEdges += dr.Contribution.DeltaEdges
		}
	}

	report.Summary = SummaryStats{
		TotalParserNodes:   totalPoNodes,
		TotalParserEdges:   totalPoEdges,
		TotalSemanticNodes: totalSmNodes,
		TotalSemanticEdges: totalSmEdges,
		TotalDeltaNodes:    totalDeltaNodes,
		TotalDeltaEdges:    totalDeltaEdges,
	}

	if totalPoNodes > 0 {
		report.Summary.AvgNodeGrowthPct = float64(totalDeltaNodes) / float64(totalPoNodes) * 100
	}
	if totalPoEdges > 0 {
		report.Summary.AvgEdgeGrowthPct = float64(totalDeltaEdges) / float64(totalPoEdges) * 100
	}

	return report
}

// saveJSON 保存结果到 JSON 文件
func saveJSON(path string, data interface{}) {
	dir := filepath.Dir(path)
	os.MkdirAll(dir, 0755)

	bytes, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		fmt.Printf("  JSON 序列化失败 %s: %v\n", path, err)
		return
	}
	if err := os.WriteFile(path, bytes, 0644); err != nil {
		fmt.Printf("  写入 %s 失败: %v\n", path, err)
	}
}

// printProviderStatus 输出已注册 Provider 的可用性状态表。
// preExec=true 表示 EnrichAll 执行前显示，preExec=false 表示执行后显示。
func printProviderStatus(mgr *semmgr.Manager, preExec bool) {
	stats := mgr.Stats()
	if len(stats) == 0 {
		fmt.Println("  (无已注册的语义 Provider)")
		return
	}

	label := "AFTER EnrichAll"
	if preExec {
		label = "BEFORE EnrichAll"
	}

	fmt.Println(strings.Repeat("-", 70))
	fmt.Printf("  Provider Status (%s)\n", label)
	fmt.Printf("  %-24s %-14s %-12s %s\n", "Provider", "Language", "Status", "Note")
	fmt.Println(strings.Repeat("-", 70))

	readyCount := 0
	totalCount := 0
	for _, s := range stats {
		icon := " "
		switch s.Status {
		case "ready":
			icon = "ok"
			readyCount++
		case "unavailable":
			icon = "--"
		default:
			icon = "??"
		}
		note := ""
		if s.LastResult != nil {
			note = fmt.Sprintf("cov=%.0f%%", s.CoveragePercent)
		}
		fmt.Printf("  %-24s %-14s %-12s %s\n", s.Name, s.Language, icon, note)
		totalCount++
	}
	fmt.Println(strings.Repeat("-", 70))
	fmt.Printf("  Ready: %d/%d  |  HasProviders: %v\n", readyCount, totalCount, mgr.HasProviders())
	fmt.Println(strings.Repeat("-", 70))
	fmt.Println()
}

// printSummary 打印汇总报告
func printSummary(report GlobalReport, outputDir string) {
	s := report.Summary
	fmt.Println("\n" + strings.Repeat("=", 60))
	fmt.Println("全局语义对比总结")
	fmt.Println(strings.Repeat("=", 60))
	fmt.Printf("分析目录数:       %d\n", report.TotalDirs)
	fmt.Printf("总耗时:           %s\n", report.TotalDuration)
	fmt.Println()
	fmt.Printf("Parser-only 总节点: %d\n", s.TotalParserNodes)
	fmt.Printf("Parser-only 总边:   %d\n", s.TotalParserEdges)
	fmt.Printf("+Semantic  总节点:  %d (+%d, %.1f%%)\n",
		s.TotalSemanticNodes, s.TotalDeltaNodes, s.AvgNodeGrowthPct)
	fmt.Printf("+Semantic  总边:    %d (+%d, %.1f%%)\n",
		s.TotalSemanticEdges, s.TotalDeltaEdges, s.AvgEdgeGrowthPct)
	fmt.Println(strings.Repeat("=", 60))

	// 按边增长率排序
	fmt.Println("\n各目录语义贡献排名:")
	type entry struct {
		name      string
		edgePct   float64
		nodePct   float64
		deltaNode int
		deltaEdge int
	}
	var entries []entry
	for _, dr := range report.DirResults {
		if dr.Contribution == nil {
			continue
		}
		entries = append(entries, entry{
			name:      dr.Directory,
			edgePct:   dr.Contribution.EdgeGrowthPct,
			nodePct:   dr.Contribution.NodeGrowthPct,
			deltaNode: dr.Contribution.DeltaNodes,
			deltaEdge: dr.Contribution.DeltaEdges,
		})
	}
	// 简单排序
	for i := 0; i < len(entries); i++ {
		for j := i + 1; j < len(entries); j++ {
			if entries[j].edgePct > entries[i].edgePct {
				entries[i], entries[j] = entries[j], entries[i]
			}
		}
	}
	for i, e := range entries {
		fmt.Printf("  %d. %-20s  +%d nodes (%.1f%%)  +%d edges (%.1f%%)\n",
			i+1, e.name, e.deltaNode, e.nodePct, e.deltaEdge, e.edgePct)
	}
	fmt.Printf("\n结果已保存至: %s/\n", outputDir)
}
