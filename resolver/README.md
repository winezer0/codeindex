# `codeindex/resolver` 语义关系解析器

## 概述

`resolver` 负责将解析阶段产生的未解析边绑定到具体节点，并执行实现关系、重写关系、方法调用、外部调用、内置符号、数据流和跨仓库关系等图解析流程。

## 主要能力

- `Resolver`：持有图存储并运行完整解析流程。
- `ResolveAll`：解析未解析目标并执行通用关系推断。
- `InferImplements`、`InferOverrides`：补充类型实现和重写关系。
- `ResolveSpeculativeDispatch`、`SynthesizeExternalCalls`：处理推测分派和外部调用。
- 跨仓库解析：根据工作区成员关系判断可达范围并解析模块依赖。
- 合同、数据流、文件归属、语言内置和裸名称绑定等专用 pass。
- `BuildResolutionReport`：生成解析覆盖率和关系统计报告。

## 处理阶段

基础解析和图增强完成后，再运行 resolver 的图级解析流程。解析结果受证据来源和置信度影响，无法可靠绑定时应保留未解析状态，避免生成错误的确定性关系。

## 测试

```bash
go test ./resolver/...
```
