# implementation notes

- `codeindex/testdata-indexer` 的全语言测试原本已显式设置 `EnableLSP=false`、`EnableSCIP=false`、`CrashIsolation=false`。
- 进一步排查 `codeindex/indexer3/phase2_resolve.go` 发现：即使 `EnableLSP=false`，测试流程仍会进入 `semanticMgr.EnrichAll(...)`，只是先调用 `DisableLSP()`；这意味着仍可能经过其他语义 provider 路径。
- 按用户要求仅修改 `codeindex/testdata-indexer` 相关测试/配置文件，因此未修改生产代码来短路 `EnrichAll`。
- 测试侧新增统一 helper：集中关闭 `EnableLSP`、`EnableSCIP`、`CrashIsolation`、`EnableContracts`，并通过观测日志断言没有出现 `semantic enrichment completed`，用于回归确认测试未真正启用语义增强完成路径。
- 若后续需要“从生产逻辑上彻底不进入语义增强流程”，建议在 `indexer3` 内增加基于 `EnableLSP/EnableSCIP` 的总开关短路；该变更不在本次测试侧修复范围内。
