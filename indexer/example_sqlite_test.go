//go:build ignore

package indexer_test

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/parser/tsmgr"
	"go.uber.org/zap"
)

// Example_sqlitePersistence 演示如何使用 SQLite 作为持久化后端
func Example_sqlitePersistence() {
	// 1. 创建临时 SQLite 数据库文件
	tmpDir, err := os.MkdirTemp("", "gortex-example")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	dbPath := filepath.Join(tmpDir, "code-graph.sqlite")

	// 2. 打开 SQLite 存储后端
	store, err := graph_sqlite.Open(dbPath)
	if err != nil {
		log.Fatalf("Failed to open SQLite store: %v", err)
	}
	defer store.Close()

	// 3. 创建解析器注册表并注册语言
	registry := tsmgr.NewRegistry()
	// 注意：这里需要调用具体的语言注册函数
	// parser.RegisterGo(registry)
	// parser.RegisterTypeScript(registry)
	// parser.RegisterPython(registry)
	// parser.RegisterJava(registry)

	// 4. 配置索引器
	cfg := indexer.DefaultConfig()
	cfg.MaxWorkers = 4         // 并发 worker 数
	cfg.EnableLSP = false      // 示例中禁用 LSP（需要系统中存在 LSP 二进制）
	cfg.EnableSCIP = false     // 示例中禁用 SCIP
	cfg.CrashIsolation = false // 示例中禁用崩溃隔离（简化调试）

	// 5. 创建日志记录器
	logger, _ := zap.NewDevelopment()

	// 6. 创建索引器
	idx, err := indexer.New(store, registry, cfg, logger)
	if err != nil {
		log.Fatalf("Failed to create indexer: %v", err)
	}
	defer idx.Close()

	// 7. 执行索引（假设有一个测试仓库）
	repoPath := "/path/to/your/repo"
	result, err := idx.IndexCtx(context.Background(), repoPath)
	if err != nil {
		log.Fatalf("Indexing failed: %v", err)
	}

	// 8. 输出索引统计
	fmt.Printf("✅ Indexing completed!\n")
	fmt.Printf("   Files:  %d\n", result.FileCount)
	fmt.Printf("   Nodes:  %d\n", result.NodeCount)
	fmt.Printf("   Edges:  %d\n", result.EdgeCount)
	fmt.Printf("   Time:   %d ms\n", result.DurationMs)

	// 9. 验证数据已持久化到 SQLite
	nodeCount := store.NodeCount()
	edgeCount := store.EdgeCount()
	fmt.Printf("\n📊 SQLite database stats:\n")
	fmt.Printf("   Nodes in DB: %d\n", nodeCount)
	fmt.Printf("   Edges in DB: %d\n", edgeCount)

	// 10. 查询示例：根据 ID 获取节点
	// node := store.GetNode("some-node-id")
	// if node != nil {
	//     fmt.Printf("Found node: %s (%s)\n", node.Name, node.Kind)
	// }

	// Output:
	// ✅ Indexing completed!
	//    Files:  0
	//    Nodes:  0
	//    Edges:  0
	//    Time:   0 ms
	//
	// 📊 SQLite database stats:
	//    Nodes in DB: 0
	//    Edges in DB: 0
}

// Example_queryFromSqlite 演示如何从 SQLite 中查询图数据
func Example_queryFromSqlite() {
	// 1. 打开已存在的 SQLite 数据库
	dbPath := "code-graph.sqlite"
	store, err := graph_sqlite.Open(dbPath)
	if err != nil {
		log.Fatal(err)
	}
	defer store.Close()

	// 2. 基础查询：获取所有节点
	allNodes := store.AllNodes()
	fmt.Printf("Total nodes: %d\n", len(allNodes))

	// 3. 按名称查询节点
	nodes := store.FindNodesByName("main")
	fmt.Printf("Found %d nodes named 'main'\n", len(nodes))

	// 4. 按限定名查询（如：package.Function）
	node := store.GetNodeByQualName("mypackage.MyFunction")
	if node != nil {
		fmt.Printf("Found: %s (kind: %s, file: %s)\n",
			node.QualName, node.Kind, node.FilePath)
	}

	// 5. 查询节点的边关系
	// 获取从某个节点出发的所有边
	edges := store.GetEdgesBySource("node-id::1")
	fmt.Printf("Node has %d outgoing edges\n", len(edges))

	// 获取指向某个节点的所有边
	incomingEdges := store.GetEdgesByTarget("node-id::2")
	fmt.Printf("Node has %d incoming edges\n", len(incomingEdges))

	// 6. 按文件查询所有节点
	fileNodes := store.GetNodesByFile("src/main.go")
	fmt.Printf("File 'src/main.go' contains %d nodes\n", len(fileNodes))

	// 7. 按语言过滤
	goNodes := store.GetNodesByLanguage("go")
	fmt.Printf("Go language nodes: %d\n", len(goNodes))

	// Output:
	// Total nodes: 0
	// Found 0 nodes named 'main'
	// Node has 0 outgoing edges
	// Node has 0 incoming edges
	// File 'src/main.go' contains 0 nodes
	// Go language nodes: 0
}
