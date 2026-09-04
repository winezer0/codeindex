# storetest

## 作用

`storetest` 是 `graph_store.Store` 的共享契约测试套件。任何新的存储后端（内存、磁盘、SQLite
或远程客户端）都可以提供一个工厂函数，复用同一组行为测试，验证其是否能作为现有图存储的替换实现。

该包不是生产运行时组件，也不负责创建或迁移数据库。它只在 Go 测试中调用后端公开 API。

## 工作原理

`RunConformance` 使用 `t.Run` 运行完整测试集合，覆盖：

- 节点、边的新增、读取、批量写入、幂等性和删除；
- 文件/仓库驱逐、节点和边统计、名称及限定名称查询；
- 按节点/边类型和仓库读取；
- 边来源、重建索引、边身份版本和并发访问；
- 内存估算、元数据保留、未解析目标；
- enrichment sidecar、死代码候选、扇入聚合和契约桥接。

每个子测试都会调用工厂函数获得独立的空存储。磁盘后端必须使用 `t.TempDir()` 隔离数据，不能依赖其他子测试留下的状态。

## 基本用法

在后端包的 `_test.go` 中调用：

```go
package graphsqlite_test

import (
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/storetest"
)

func TestSQLiteStoreConformance(t *testing.T) {
	storetest.RunConformance(t, func(t *testing.T) graph_store.Store {
		path := filepath.Join(t.TempDir(), "graph.db")
		return newTestStore(t, path)
	})
}
```

内存后端的最小形式如下：

```go
storetest.RunConformance(t, func(t *testing.T) graph_store.Store {
		return graph_memory.New()
})
```

## Factory 约束

`Factory` 的签名为：

```go
type Factory func(t *testing.T) graph_store.Store
```

工厂必须满足：

- 每次调用返回全新的空存储；
- 返回值实现 `graph_store.Store` 的全部必需行为；
- 后端初始化失败时通过测试失败机制报告，而不是返回共享的半初始化对象；
- 测试结束时资源可由 `t.Cleanup` 或后端自身安全释放。

## 注意事项

- 新后端应先通过本包，再宣称与现有 `Store` 实现兼容。
- 契约测试关注可观察行为，不应依赖某个后端的内部排序或存储布局。
- 单个用例失败时可直接使用 Go 的子测试名称定位具体契约。
