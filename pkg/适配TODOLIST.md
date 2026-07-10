# 适配 TODO List — `pkg/`

## 1. `pkg/stdlib/`

### `stdlib.go`

**位置**: 第109行注释

**当前代码**: 注释提到 `"std::collections::HashMap" → "std"` 的 `::` 分隔符

**问题**: 这是 Rust 语言标准库模块路径中的 `::`，不是节点 ID 格式中的 `::`。✅ **无需修改**。

### `data.go`

**位置**: 第88行

**当前内容**: `"std::", "boost::"` 等 Rust/C++ 标准库前缀

**问题**: 这些是语言特定标准库的前缀字符串，不是节点 ID 格式。✅ **无需修改**。

### `stdlib_test.go`

**位置**: 第52, 86, 87, 169, 188, 215, 324, 354行

**当前内容**: 测试输入中使用了 `"std::collections::HashMap"` 等 Rust/C++ 标准库路径字符串。

**状态**: 这是语言标准库路径格式，不是节点 ID 格式。✅ **无需修改**。

---

## 2. `pkg/lang/` / `pkg/pathkey/` / `pkg/tokenize/` / `pkg/excludes/`

**状态**: 这些包不处理节点 ID 格式 ✅ 全部无需修改