# 规则 SARIF 读写

为独立规则引擎提供 SARIF 构建和解析，不依赖 MGSAST 的报告或模型类型。

- `Finding`、`Location`、`FlowHop`：构建报告所需的规则结果与路径位置。
- `BuildConfig` / `DefaultBuildConfig` / `Build`：配置并生成 SARIF 文本。
- `ParseSarifJSON` / `ParseSarifFile`：解析 SARIF 漏洞结果。
- `LoadReport`：读取完整 SARIF 文档。
- `Level` / `MapLevel`：转换严重等级。

MGSAST 可在自身报告适配边界调用本包；模型复核和审计状态仍由 MGSAST 管理。

回归测试位于 `builder_test.go`、`parser_test.go`。
