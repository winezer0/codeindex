# intern

## 作用

`intern` 提供进程级字符串驻留表，适合代码图中大量重复出现的节点 ID、文件路径和限定名称。相同内容只保留一份底层字符串，减少重复分配和内存占用。

驻留表是有意设计成进程生命周期的数据结构：它不会主动缩容或回收已驻留字符串。该取舍适合有限且高重复率的代码图标识符，不适合无界的用户输入。

## 工作原理

表由 64 个分片组成，每个分片维护独立的读写锁和字符串映射。`String` 先用 FNV-1a
将输入分配到分片，再执行读锁查找；未命中时升级为写锁并进行二次检查。这样可以降低多仓库并发预热时的全局锁竞争。

空字符串直接返回空字符串，不进入驻留表。`Len` 遍历全部分片并统计当前唯一字符串数量。

## 基本用法

```go
pathA := intern.String("repo/pkg/service.go")
pathB := intern.String("repo/pkg/service.go")

// pathA and pathB have the same content and share the interned storage.
fmt.Println(pathA == pathB, intern.Len())
```

通常在创建节点或边的稳定 ID、文件路径和重复元数据时调用：

```go
node.FilePath = intern.String(node.FilePath)
node.ID = intern.String(node.ID)
```

## API

- `String(s string) string`：返回输入内容的全局驻留实例，线程安全；
- `Len() int`：返回当前驻留条目数，主要用于诊断和测试。

## 注意事项

- 不要把不受控、近乎无限的外部文本全部传入；驻留字符串会一直存活到进程退出。
- `Len` 是诊断指标，不应作为业务逻辑的容量判断。
- 驻留只保证内容复用，不改变字符串的语义或生命周期管理方式。
