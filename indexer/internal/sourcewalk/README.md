# sourcewalk

## 职责

负责仓库文件遍历、排除规则、语言筛选、文件大小限制及稳定的扫描结果收集。

## 不负责

不读取源码正文，不调用 Parser，不做 Scope、节点或图写入，也不执行增量依赖判断。

## API、输入与输出

主要 API 为 `Walk`，输入由 `sourcewalk.Options` 提供：根目录、大小上限、排除策略和语言检测器；输出为 `Result`，包含 `WalkedFile`、超大文件及跳过字节数。

## 依赖与数据流

`indexer` 在 Phase 1 和增量流程中调用本包；本包依赖 `pkg/excludes` 及语言检测接口，不依赖 `indexer`。数据流为：目录项 → 排除/语言/大小过滤 → `Result` → 解析调度或元数据记录。

## 测试

```text
go test ./indexer/internal/sourcewalk -count=1
```

## 限制

遍历是单线程的；访问错误按现有行为跳过并继续。语言检测器为空时不会收集文件；性能受文件系统遍历和检测器实现影响。
