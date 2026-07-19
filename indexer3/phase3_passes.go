package indexer3

import (
	"os"
	"path/filepath"

	"github.com/winezer0/codeindex/contracts3/matching"
	"github.com/winezer0/codeindex/contracts3/matching/bind"
	"github.com/winezer0/codeindex/contracts3/matching/prefix"
	"github.com/winezer0/codeindex/contracts3/matching/wrapper"
	"github.com/winezer0/codeindex/contracts3/synthesis"
	"github.com/winezer0/parser/basetypes"
	"go.uber.org/zap"
)

// Phase3GraphPasses runs graph-wide derivation passes after edge resolution.
// This phase reads from and writes to the graph — contracts matching,
// wrapper inlining, and route prefix joining.
func (idx *Indexer3) Phase3GraphPasses() {
	if idx.contractRegistry == nil {
		return
	}

	// Phase 3.0: 语义数据流富化 — 将 EdgeArgOf 的 semantic_category 提取到 contract_meta
	if n := synthesis.EnrichFromDataflow(idx.graph); n > 0 {
		idx.logger.Debug("dataflow enrichment applied",
			zap.Int("meta_fields", n))
	}

	// 配对：按契约 ID + workspace/project 隔离配对 provider↔consumer。
	matchResult := matching.Match(idx.contractRegistry)

	// 将匹配结果写入图：provider↔consumer 契约关系边。
	for _, link := range matchResult.Matched {
		if link.Provider.SymbolID == "" || link.Consumer.SymbolID == "" {
			continue
		}
		if link.Provider.SymbolID == link.Consumer.SymbolID {
			continue
		}
		idx.graph.AddEdge(&basetypes.Edge{
			From:       link.Provider.SymbolID,
			To:         link.Consumer.SymbolID,
			Kind:       basetypes.EdgeProvides,
			SourceFile: link.Provider.FilePath,
			Line:       link.Provider.Line,
			Confidence: 0.85,
			Origin:     basetypes.OriginASTInferred,
			Meta: map[string]any{
				basetypes.MetaContractID: link.ContractID,
				basetypes.MetaCrossRepo:  link.CrossRepo,
			},
		})
	}

	// 绑定：基于名称的孤儿 consumer 契约解析。
	for _, orphan := range matchResult.OrphanConsumers {
		if orphan.SymbolID != "" {
			continue
		}
		var candidates []bind.NodeInfo
		for _, n := range idx.graph.GetRepoNodes("") {
			if n == nil || n.Kind == basetypes.KindFile || n.Kind == basetypes.KindContract {
				continue
			}
			candidates = append(candidates, bind.NodeInfo{
				ID:       n.ID,
				Name:     n.Name,
				Kind:     string(n.Kind),
				FilePath: n.FilePath,
				Line:     n.StartLine,
				Meta:     n.Meta,
			})
		}
		if resolved, _, ok := bind.ResolveContract(orphan, candidates,
			[]bind.Resolver{bind.NameBasedResolver{}}); ok {
			orphan.SymbolID = resolved
		}
	}

	// 内联包装器：BFS 遍历调用图，展开 /{param} consumer 契约。
	allEdges := idx.graph.GetRepoEdges("")
	revIndex := make(map[string][]*basetypes.Edge)
	for _, e := range allEdges {
		revIndex[e.To] = append(revIndex[e.To], e)
	}
	inlined := wrapper.InlineWrappers(
		idx.contractRegistry.All(),
		func(id string) []*basetypes.Edge { return revIndex[id] },
		func(id string) *basetypes.Node { return idx.graph.GetNode(id) },
		func(n *basetypes.Node) ([]byte, bool) { return idx.readSourceForNode(n) },
	)
	for _, c := range inlined {
		idx.contractRegistry.Add(c)
	}

	// 路由前缀：检测框架 Router 前缀声明，拼接到契约路径。
	scanFiles := idx.scanFilePaths()
	prefix.JoinRouterPrefixes(idx.contractRegistry, scanFiles, idx.readSourceForPath)
}

// readSourceForNode reads the source file corresponding to a graph node from disk.
func (idx *Indexer3) readSourceForNode(n *basetypes.Node) ([]byte, bool) {
	if n == nil || n.FilePath == "" {
		return nil, false
	}
	diskPath := idx.resolveDiskPath(n.FilePath)
	data, err := os.ReadFile(diskPath)
	if err != nil {
		return nil, false
	}
	return data, true
}

// readSourceForPath reads source file content from disk for the given path.
func (idx *Indexer3) readSourceForPath(filePath string) []byte {
	diskPath := idx.resolveDiskPath(filePath)
	data, _ := os.ReadFile(diskPath)
	return data
}

// scanFilePaths returns all indexed file paths from the graph.
func (idx *Indexer3) scanFilePaths() []string {
	nodes := idx.graph.GetRepoNodes(idx.repoPrefix)
	seen := make(map[string]struct{})
	var paths []string
	for _, n := range nodes {
		if n == nil || n.FilePath == "" {
			continue
		}
		if _, ok := seen[n.FilePath]; ok {
			continue
		}
		seen[n.FilePath] = struct{}{}
		paths = append(paths, n.FilePath)
	}
	return paths
}

// resolveDiskPath converts a logical path to a physical disk path.
func (idx *Indexer3) resolveDiskPath(filePath string) string {
	if idx.rootPath == "" {
		return filePath
	}
	return filepath.Join(idx.rootPath, filePath)
}
