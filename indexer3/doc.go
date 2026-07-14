// Package indexer 提供简化后的代码索引器，专注于：
// 1. 代码语法结构解析（AST → Nodes/Edges）
// 2. 语义信息增强（LSP/SCIP）
// 3. 边关系解析（Import/Reference/Call 等）
// 4. 图数据持久化（SQLite/内存）
//
// 与原始版本相比，移除了以下功能：
// - search 包相关（BM25/Bleve 全文搜索）
// - query 包相关（高级查询引擎、rerank）
// - vector embedding（向量嵌入索引）
// - trigram grep（文本搜索）
//
// 使用示例：
//
//	// 1. 创建 SQLite 存储后端
//	store, err := graph_sqlite.Open("code-graph.sqlite")
//	if err != nil {
//	    log.Fatal(err)
//	}
//	defer store.Close()
//
//	// 2. 创建解析器注册表
//	registry := parser.NewRegistry()
//	parser.RegisterGo(registry)
//	parser.RegisterTypeScript(registry)
//	// ... 注册其他语言
//
//	// 3. 配置索引器
//	cfg := indexer3.DefaultConfig()
//	cfg.EnableLSP = true   // 启用 LSP 语义增强
//	cfg.EnableSCIP = true  // 启用 SCIP 语义索引
//
//	// 4. 创建索引器
//	idx, err := indexer3.New(store, registry, cfg, logger)
//	if err != nil {
//	    log.Fatal(err)
//	}
//	defer idx.Close()
//
//	// 5. 执行索引
//	result, err := idx.IndexCtx(ctx, "/path/to/repo")
//	if err != nil {
//	    log.Fatal(err)
//	}
//
//	fmt.Printf("Indexed %d files, %d nodes, %d edges\n",
//	    result.FileCount, result.NodeCount, result.EdgeCount)
package indexer3
