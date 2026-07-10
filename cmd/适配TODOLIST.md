# 适配 TODO List — `cmd/`

## 1. `cmd/semantic/main.go`

**位置**: 第130行 `analyzeDirectory`

**状态**: 命令行工具，通过 `semantic/semmgr.Manager` 工作，不直接操作 ID 格式 ✅ 无需修改

---

## 2. `cmd/semantic_check/`

**状态**: 分析脚本目录，不涉及核心格式 ✅ 无需修改