# identity

## 职责

负责 CodeUnit 计算、Access Scope/Friend Project、BuildIdentity 应用，以及节点、边、数据流事实和常量值的身份重写。

## 不负责

不直接写图，不执行 Scope 注册/写入校验，不解析源码，也不进行导入或候选裁决。

## API、输入与输出

主要 API 为 `ApplyIdentityScope`、`RewriteScopedNodes`、`IndexContext.ApplyNodeResolution`、`ApplyCodeUnitIdentity` 和 `CodeUnitCoordinates`。输入是 Parser ExtractionResult、仓库/项目身份、BuildIdentity Provider 和友元配置；输出是 canonical 节点 ID 映射、修复统计和诊断。

## 依赖与数据流

`indexer` 计算上下文后直接调用本包；本包复用 `buildidentity`、`language`、`scope`、Parser basetypes 和 `graphboundary` 的 metadata API，不依赖根包。数据流为：Parser 事实 → 身份应用 → ID 重写 → graphboundary 校验/写入。

## 测试

```text
go test ./indexer/internal/identity -count=1
```

## 限制

CodeUnit 和可见性规则遵循现有多语言策略；BuildIdentity 缺失或冲突只产生既有诊断并保留图事实，不引入评分或新的解析状态。
