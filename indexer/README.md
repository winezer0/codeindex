# `codeindex/indexer` 代码索引引擎

## 概述

`indexer` 编排从源代码到语义图的完整索引流程，支持单仓库和多仓库模式。它连接预扫描、语言解析、图增强、关系解析以及语义提供方，输出可供查询和审计使用的索引结果。

## 核心组件

- `Indexer`：处理单个仓库的索引任务。
- `MultiIndexer`：管理多个工作区、仓库及跨工作区依赖。
- `IndexConfig`、`RepoConfig`：配置索引范围、阶段和仓库信息。
- `IndexCtx`、`IndexLayout`、`IndexPrecontext`：从不同入口启动索引。
- `IndexResult`、`MultiIndexResult`：保存图、统计和错误信息。
- `Phase0PreScan`、`Phase2EnrichGraph`、`Phase3ResolveGraph`：执行主要索引阶段。

## 生命周期

创建索引器后可重复执行受支持的索引入口；使用完成后调用 `Close` 释放语言解析器、语义提供方和图存储相关资源。多仓库索引前应先注册工作区及仓库前缀，并明确跨工作区依赖。

## 测试

```bash
go test ./indexer
```
