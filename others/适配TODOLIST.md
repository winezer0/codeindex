# 适配 TODO List — `others/`

## 1. `others/cfg/cfg.go`

**位置**: 第71行

**当前代码**: 内部使用 `Edge` 结构体中的边信息

**状态**: 通过 `*basetypes.Edge` 结构体工作，不直接操作 ID 格式字符串 ✅ 无需修改

---

## 2. `others/astquery/`, `others/dataflow/`, `others/intern/`, `others/platform/`

**状态**: 这些包不处理节点 ID 格式 ✅ 全部无需修改