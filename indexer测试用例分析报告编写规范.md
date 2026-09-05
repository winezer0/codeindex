# 索引器分析报告编写规范

本文档定义索引器（`internal/indexer`）分析报告的编写标准和格式要求，确保对索引器各阶段（解析→解析器→语义增强）产生的图数据变化进行系统性的描述和人工验证。

---

## 一、报告整体结构

每份报告应包含以下章节：

```
一、索引概述
二、索引前后状态对比
    2.1 各阶段变化汇总
    2.2 整体统计
    2.3 解析器阶段 (Parser) — 初始边详情
    2.4 边解析阶段 (Resolver) — 修改/新增边详情
    2.5 语义增强阶段 (Semantic) — 确认/修改/新增边详情
三、索引器各阶段增强总结
四、数据流参数重写 (Dataflow Materialization)
五、准确性分析
六、缺陷与不足
七、测试覆盖分析
八、总结
```

---

## 二、索引概述

提供索引测试的基本信息：

- **测试文件**: 指明执行索引的测试 Go 文件路径
- **测试目录**: 指明索引的目标源代码目录（如 `testdata/go/`）
- **索引配置**: 列出 `IndexConfig` 的关键开关状态（CrashIsolation / EnableLSP / EnableSCIP 等）
- **图存储**: 指明使用的存储后端（`graph_memory` 或 `graph_sqlite`）
- **测试时间**: 记录测试执行的日期
- **测试结果**: ✅ PASS / ❌ FAIL

---

## 三、索引前后状态对比

### 3.1 各阶段变化汇总

索引器分为三个主要阶段：

| 阶段                  | 作用                              | 边操作类型                                         |
|---------------------|---------------------------------|-----------------------------------------------|
| **Parser (AST 解析)** | Tree-sitter 解析源文件，生成初始节点和边      | **新增** — 所有初始节点和边                             |
| **Resolver (边解析)**  | 将 `unresolved::*` 占位符解析为真实节点 ID | **修改** — 更新边的 To/From 端点                      |
|                     | 推断接口实现关系                        | **新增** — `EdgeImplements`                     |
|                     | 构建模块依赖关系                        | **新增** — `EdgeDependsOnModule` / `KindModule` |
|                     | 守卫跨包调用                          | **还原** — 将弱跨包边回退到 `unresolved::*`             |
|                     | 数据流参数重写                         | **删除+新增** — `EdgeArgOf` / `EdgeReturnsTo`     |
| **Semantic (语义增强)** | LSP/SCIP Provider 确认、修正、新增边     | **确认/修改/新增**                                  |

汇总表格式：

| 边类型 (Kind)   | Parser 新增 | Resolver 修改 | Resolver 新增 | Resolver 还原 | Semantic 确认 | Semantic 新增 |
|--------------|-----------|-------------|-------------|-------------|-------------|-------------|
| `calls`      | 3         | 2           | 0           | 0           | 2           | 0           |
| `imports`    | 2         | 2           | 0           | 0           | 0           | 0           |
| `implements` | 1         | 1           | 1           | 0           | 1           | 0           |
| ...          | ...       | ...         | ...         | ...         | ...         | ...         |

### 3.2 整体统计

| 指标            | 值 | 说明                                                     |
|---------------|---|--------------------------------------------------------|
| Parser 生成节点数  | N | Tree-sitter 解析生成的节点总数                                  |
| Parser 生成边数   | N | Tree-sitter 解析生成的边总数                                   |
| Resolver 修改边数 | N | Resolver 更新了 To/From 端点的边数                             |
| Resolver 新增边数 | N | Resolver 新增的边数（implements/overrides/depends_on_module） |
| Resolver 还原边数 | N | Resolver 因跨包守卫还原为 unresolved 的边数                       |
| Dataflow 重写边数 | N | Dataflow 参数重写涉及的边数                                     |
| 语义确认边数        | N | Semantic Provider 确认的边数（Confidence 提升）                 |
| 语义新增边数        | N | Semantic Provider 新增的边数                                |
| 最终总节点数        | N | 索引完成后图中的节点总数                                           |
| 最终总边数         | N | 索引完成后图中的边总数                                            |
| 覆盖文件数         | N | 索引涉及的文件数                                               |

### 3.3 解析器阶段 (Parser) — 初始边详情

**要求**：详细列出 Parser 阶段生成的所有边，包括：

| 来源节点 (From)         | 边类型 (Kind)   | 目标节点 (To)                  | 文件位置         | 说明         |
|---------------------|--------------|----------------------------|--------------|------------|
| `file.go::FooFunc`  | `calls`      | `unresolved::bar.Baz`      | `file.go:15` | 跨文件调用，目标未决 |
| `file.go::MyStruct` | `extends`    | `unresolved::BaseStruct`   | `file.go:5`  | 继承关系，目标未决  |
| `file.go::MyStruct` | `implements` | `unresolved::IMyInterface` | `file.go:5`  | 接口实现，目标未决  |
| `file.go`           | `imports`    | `unresolved::import::fmt`  | `file.go:2`  | 导入语句       |
| `file.go::FooFunc`  | `arg_of`     | `unresolved::*.bar.Baz`    | `file.go:15` | 参数传递，目标未决  |

**特别说明**：

- Parser 阶段生成的边中，`To` 字段可能包含 `unresolved::`、`external::` 等占位符前缀，表示该边的目标尚未解析
- 这些占位符将在后续的 Resolver 和 Semantic 阶段被逐步替换为真实的节点 ID

### 3.4 边解析阶段 (Resolver) — 修改/新增边详情

格式要求：

#### 3.4.1 修改的边 (Resolved Edges)

| 来源节点 (From)         | 边类型 (Kind)   | 目标节点 (To)                          | 是否正确 | 文件位置         | 修改前 (Parser)               | 修改后 (Resolver)                     | 解析方式      |
|---------------------|--------------|------------------------------------|------|--------------|----------------------------|------------------------------------|-----------|
| `file.go::FooFunc`  | `calls`      | `fmt/bar.go::Baz`                  | ✅    | `file.go:15` | `unresolved::bar.Baz`      | `fmt/bar.go::Baz`                  | import 解析 |
| `file.go::MyStruct` | `extends`    | `base/struct.go::BaseStruct`       | ✅    | `file.go:5`  | `unresolved::BaseStruct`   | `base/struct.go::BaseStruct`       | 类型引用解析    |
| `file.go::MyStruct` | `implements` | `iface/interface.go::IMyInterface` | ✅    | `file.go:5`  | `unresolved::IMyInterface` | `iface/interface.go::IMyInterface` | 类型引用解析    |

**是否正确的判定规则**：

- `✅` — 可在代码中明确验证，边指向了正确的实际定义
- `❌` — 无法在代码中确认，或边指向了错误的目标
- `⚠️` — 当前信息不足，无法判断是否正确

**人工判定要求**：

- 每一行的 `是否正确` 列必须通过阅读实际被分析的源代码来填写
- 逐条对照源文件中的调用/继承/实现语句与解析后的目标节点
- 如果边被 Resolver 保留为 `unresolved::*` 或 `external::*` 且无法在代码中确定原因，应标注为 `⚠️` 并在说明中写明原因

#### 3.4.2 新增的边 (Added Edges)

**InferImplements 新增**：

| 来源节点 (From)                                | 边类型 (Kind)   | 目标节点 (To)                         | 是否正确 | 文件位置                          | 判定依据                                 |
|--------------------------------------------|--------------|-----------------------------------|------|-------------------------------|--------------------------------------|
| `impl/foo.go::FooImpl`                     | `implements` | `iface/bar.go::BarInterface`      | ✅    | `impl/foo.go:1`               | FooImpl 实现了 BarInterface 的所有方法       |
| `cmd_exec/InterfaceImpl.go::InterfaceImpl` | `implements` | `iface/VulnRunner.go::VulnRunner` | ❌    | `cmd_exec/InterfaceImpl.go:1` | InterfaceImpl 并未实现 VulnRunner（仅测试示例） |

**要求**：逐条列出每一条新增的 `EdgeImplements` 边，说明其是否正确，并给出判定依据。

**判定方法**：

- 对于 `EdgeImplements`：阅读接口定义和实现类型的方法集，检查是否所有接口方法都有对应实现
- 注意：Go 的结构化隐式实现可能导致误报（方法名匹配但语义不匹配）

#### 3.4.3 还原的边 (Reverted Edges)

| 来源节点 (From)        | 边类型 (Kind) | 文件位置         | 还原前 (Resolver 修改)    | 还原后               | 还原原因      |
|--------------------|------------|--------------|----------------------|-------------------|-----------|
| `file.go::FooFunc` | `calls`    | `file.go:20` | `other/repo.go::Bar` | `unresolved::Bar` | 目标不在导入闭包内 |

**要求**：列出所有被 `guardCrossPackageCallEdges` 还原的边，分析还原是否正确。

### 3.5 语义增强阶段 (Semantic) — 确认/修改/新增边详情

#### 3.5.1 确认的边 (Confirmed Edges)

| 来源节点 (From)                         | 边类型 (Kind) | 目标节点 (To)                               | 是否正确 | 文件位置             | 修改前 (Parser)         | 修改后 (Semantic)                          | Provider         |
|-------------------------------------|------------|-----------------------------------------|------|------------------|----------------------|-----------------------------------------|------------------|
| `func_call.ts::FuncCall.runByChild` | `calls`    | `common/VulnParent.ts::VulnParent.exec` | ✅    | `func_call.ts:8` | `unresolved::*.exec` | `common/VulnParent.ts::VulnParent.exec` | typescript-types |

**确认边的机制**：

1. **Parser 预生成边**：Tree-sitter 解析器阶段 1 会预生成一些边，其 `Confidence < 1.0`（可信度较低）
2. **Provider 确认边**：语义分析 Provider 在处理时：
    - 调用 `claimEdge` 查找是否有 Parser 预生成的相同边
    - 如果找到，将 `Confidence` 提升到 `1.0`，标记为 `"EXTRACTED"`
3. **确认的意义**：表示 Provider 验证了 Parser 预生成边的正确性

#### 3.5.2 修改的边 (Upgraded Edges)

与 3.5.1 格式相同。区别在于，修改的边是 Provider 将边的目标从占位符（`unresolved::*`）改变为精确的节点 ID。

#### 3.5.3 新增的边 (Semantic-Added Edges)

| 来源节点 (From)    | 边类型 (Kind) | 目标节点 (To)     | 是否正确 | 文件位置         | Provider         |
|----------------|------------|---------------|------|--------------|------------------|
| `file.ts::Foo` | `calls`    | `bar.ts::Baz` | ✅    | `file.ts:10` | typescript-types |

---

## 四、数据流参数重写 (Dataflow Materialization)

### 4.1 EdgeArgOf 重写

**机制**：Parser 生成的 `EdgeArgOf` 边指向被调用函数节点。`materializeDataflowParams` 将其重写为指向具体的 `KindParam` 节点。

| 来源节点 (From)        | 边类型 (Kind) | 文件位置         | 重写前 To            | 重写后 To                    | 参数位置 |
|--------------------|------------|--------------|-------------------|---------------------------|------|
| `file.go::FooFunc` | `arg_of`   | `file.go:15` | `fmt/bar.go::Baz` | canonical `ToNode` parameter ID | 0    |

**人工验证方法**：

- 阅读源代码中调用语句的参数位置
- 对照被调用函数的参数列表，确认重写后的参数节点索引是否正确
- 对于可变参数、超出声明参数范围的调用，边应保持指向函数节点（不重写）

### 4.2 EdgeReturnsTo 重写

**机制**：将 `EdgeReturnsTo` 边的 From 从调用方函数重写为已解析的被调用方。

| 来源节点 (From)        | 边类型 (Kind)   | 文件位置         | 重写前 From           | 重写后 From          | 调用行 |
|--------------------|--------------|--------------|--------------------|-------------------|-----|
| `file.go::FooFunc` | `returns_to` | `file.go:15` | `file.go::FooFunc` | `fmt/bar.go::Baz` | 15  |

**人工验证方法**：

- 阅读源文件中调用语句所在行
- 确认同一行存在对应的 `EdgeCalls` 边且目标已被 Resolver 解析
- 确认重写后的 From 与调用的目标函数一致

### 4.3 统计

| 指标                     | 值 |
|------------------------|---|
| EdgeArgOf 重写数          | N |
| EdgeReturnsTo 重写数      | N |
| 保持不重写（目标仍为 unresolved） | N |

---

## 五、索引器各阶段增强总结

总结每个阶段对图数据的贡献：

### 5.1 Parser 阶段

列出 Parser 生成的主要节点类型和边类型分布：

| 节点类型         | 数量  | 占比  | 说明   |
|--------------|-----|-----|------|
| KindFile     | N   | N%  | 文件节点 |
| KindFunction | N   | N%  | 函数定义 |
| KindType     | N   | N%  | 类型定义 |
| ...          | ... | ... | ...  |

| 边类型            | 数量  | 占比  | 说明   |
|----------------|-----|-----|------|
| EdgeCalls      | N   | N%  | 函数调用 |
| EdgeReferences | N   | N%  | 引用   |
| EdgeImports    | N   | N%  | 导入   |
| ...            | ... | ... | ...  |

### 5.2 Resolver 阶段

总结 Resolver 的增强效果：

| 增强类型        | 数量 | 说明                             |
|-------------|----|--------------------------------|
| import 解析   | N  | 将 import::path 解析为文件节点         |
| 类型引用解析      | N  | 将 unresolved::TypeName 解析为类型节点 |
| 方法调用解析      | N  | 将 unresolved::*.Method 解析为方法节点 |
| 函数调用解析      | N  | 将 unresolved::FuncName 解析为函数节点 |
| 接口实现推断      | N  | 新增 EdgeImplements 边            |
| 方法分发投影      | N  | 查询期 `EdgeMethodDispatchTo` 关系  |
| 跨包守卫还原      | N  | 还原弱跨包调用                        |
| Go 方法接收者重绑定 | N  | 修复跨文件方法接收者                     |
| 内建函数归属      | N  | 将 Go 内建绑定到 builtin::go::*      |
| 外部调用归属      | N  | 构建依赖/标准库模块节点                   |
| 裸名作用域绑定     | N  | 将函数体内局部变量引用绑定到 KindLocal       |

### 5.3 Semantic 阶段

总结语义 Provider 的增强效果：

| Provider         | 确认边数 | 修改边数 | 新增边数 | 说明       |
|------------------|------|------|------|----------|
| typescript-types | N    | N    | N    | TS 类型推导  |
| go-typecheck     | N    | N    | N    | Go 类型检查  |
| LSP (gopls)      | N    | N    | N    | LSP 辅助解析 |
| ...              | ...  | ...  | ...  | ...      |

### 5.4 Contract 阶段

| 指标                             | 值 |
|--------------------------------|---|
| HTTP 合约提取数                     | N |
| gRPC 合约提取数                     | N |
| KindContract 节点数               | N |
| EdgeConsumes / EdgeProvides 边数 | N |

---

## 六、准确性分析

详细分析索引结果与源代码的一致性。

### 6.1 完全正确的索引

列举出索引结果与源代码完全一致的全部场景/节点/边类型，并说明其正确性。

### 6.2 部分正确的索引

列举出索引结果存在歧义或部分不准的场景，分析其原因（例如：类型信息不足无法准确判断目标、多态调用导致多个候选目标等）。

### 6.3 错误索引

列举出索引结果明显错误的场景（例如：Resolved 边指向了错误的函数/类型），分析根源：

| 问题 | 错误描述                     | 根源分析               | 影响     |
|----|--------------------------|--------------------|--------|
| D1 | `calls` 边 A → B 应为 A → C | 同名函数名匹配错误          | 调用图精度  |
| D2 | `implements` 边 A → B 不存在 | 方法名巧合匹配（Go 隐式实现误报） | 接口关系图  |
| D3 | 跨包调用被误还原                 | 导入路径解析不完整          | 跨包引用丢失 |

---

## 七、缺陷与不足

### 7.1 缺陷列表

| ID | 缺陷描述         | 严重程度 | 影响范围   |
|----|--------------|------|--------|
| D1 | 跨包调用守卫过于严格   | 中    | 跨包调用图  |
| D2 | Go 结构体隐式实现误报 | 低    | 接口实现关系 |

### 7.2 缺陷原因分析

| 缺陷 | 根因分析                                               |
|----|----------------------------------------------------|
| D1 | guardCrossPackageCallEdges 仅基于 import 闭包判断，未考虑间接依赖 |
| D2 | InferImplements 仅基于方法名匹配，未检查方法签名                   |

### 7.3 优化建议

| 缺陷 | 建议                                      | 优先级 |
|----|-----------------------------------------|-----|
| D1 | 引入可达性传递闭包，放宽守卫条件                        | P1  |
| D2 | 结合 Semantic Provider 的类型信息验证 implements | P2  |

---

## 八、关于 resolveTypeScriptAliases 的说明

由于 `resolveTypeScriptAliases()` 的实现目前不包含实际的 import 提取逻辑（`getFileImports` 为空桩），TS
路径别名解析在索引过程中不产生任何有效边变更。关于此功能的测试应单独在 `internal/enhance/tsaliasutil/` 层面进行。

---

## 九、测试覆盖分析

### 9.1 测试验证点

列出当前测试覆盖的断言点：

| 验证点      | 断言方式           | 覆盖阶段     | 说明     |
|----------|----------------|----------|--------|
| 节点数不为 0  | assert.Greater | Parser   | 基础解析验证 |
| 边数不为 0   | assert.Greater | Parser   | 基础解析验证 |
| 语义确认边数   | assert.Equal   | Semantic | 精确确认计数 |
| 特定边的目标节点 | assert.Equal   | Resolver | 精确解析验证 |

**要求**：优先使用精确的字符串断言（`assert.Equal`），而非数量比较（`assert.Greater`），以确保结果的可复现性和确定性。

### 9.2 覆盖亮点

强调查试覆盖的充分之处（例如覆盖了关键语言的跨文件调用、泛型、接口实现等复杂场景）。

### 9.3 覆盖不足

指出测试覆盖的薄弱环节（例如缺少某种边类型的精确验证、缺少特定语言的测试数据、缺少边缘 case 等）。

---

## 十、总结

### 10.1 功能完整性

对索引器的整体功能完整性给出评价。

### 10.2 主要能力

列举索引器正确实现的主要功能点。

### 10.3 主要限制

总结目前已知的主要限制和不足。

### 10.4 优先级改进建议

| 优先级 | 改进项                                       | 预期效果         |
|-----|-------------------------------------------|--------------|
| P0  | 补充 resolveTypeScriptAliases 的 import 提取实现 | 启用 TS 路径别名解析 |
| P1  | 增强跨包守卫的导入闭包分析                             | 减少误还原        |
| P2  | 添加更多语言的精确边断言测试                            | 提高测试覆盖率      |

---

## 附录

### A. 索引器三阶段流程图

```
源文件 (Source Code)
    │
    ▼
┌─────────────────────────────────────────────────┐
│ Stage 1: Parser (AST 解析)                       │
│                                                   │
│  Nodes: KindFile, KindFunction, KindType, ...    │
│  Edges: EdgeCalls(unresolved::*),               │
│         EdgeImports(unresolved::import::path),   │
│         EdgeExtends(unresolved::*),              │
│         EdgeArgOf, EdgeReturnsTo, ...            │
└──────────────────────┬──────────────────────────┘
                       │
                       ▼
┌──────────────────────────────────────────────────────┐
│ Stage 2: Resolver (边解析)                            │
│                                                        │
│  Resolver.ResolveAll():                                │
│    ├─ resolveImport()    — 导入解析                    │
│    ├─ resolveExtern()    — 外部符号解析                │
│    ├─ resolveTypeRef()   — 类型引用解析                │
│    ├─ resolveMethodCall()— 方法调用解析                │
│    ├─ resolveFunctionCall()— 函数调用解析              │
│    └─ ...                                             │
│                                                        │
│  Post-passes:                                          │
│    ├─ guardCrossPackageCallEdges() — 跨包调用守卫       │
│    ├─ rebindGoMethodReceivers()    — Go 方法接收者重绑定│
│    ├─ bindBareNameScopeRefs()      — 裸名作用域绑定     │
│    ├─ bindGenericParamRefs()       — 泛型参数绑定       │
│    ├─ attributeGoBuiltins()        — Go 内建归属        │
│    ├─ attributeGoExternalCalls()   — Go 外部调用归属    │
│    ├─ resolveRelativeImports()     — 相对导入解析       │
│    └─ attributeNonGoModuleImports()— 非 Go 模块归属     │
│                                                        │
│  materializeDataflowParams():                          │
│    ├─ rewriteArgOf()    — 参数位置重写                 │
│    └─ rewriteReturnsTo()— 返回值归属重写               │
│                                                        │
│  InferImplements():    — 接口实现推断 (新增边)          │
│  MethodDispatchIndex:        — 查询期方法分发投影             │
│  resolveTypeScriptAliases(): — TS 别名解析 (当前空壳)   │
└──────────────────────┬───────────────────────────────┘
                       │
                       ▼
┌──────────────────────────────────────────────────────┐
│ Stage 3: Semantic (语义增强)                          │
│                                                        │
│  EnrichAll():                                          │
│    ├─ tstypes Provider     — TS 类型推导               │
│    ├─ golsp Provider       — Go LSP 辅助               │
│    ├─ goanalysis Provider  — Go 静态分析               │
│    ├─ scip Provider        — SCIP 语义索引             │
│    └─ ...                                             │
│                                                        │
│  确认边: Confidence < 1.0 → Confidence = 1.0           │
│  修改边: unresolved::* → 精确节点 ID                   │
│  新增边: 完全由 Provider 发现的新边                     │
└──────────────────────┬──────────────────────────────┘
                       │
                       ▼
              ┌─────────────────┐
              │ 最终代码图数据   │
              │ (Nodes + Edges) │
              └─────────────────┘
```

### B. 边类型速查表

| 边类型                         | 阶段               | 操作        | 目标模式 (Before)               | 目标 (After)                       |
|-----------------------------|------------------|-----------|-----------------------------|----------------------------------|
| `EdgeCalls`                 | Parser           | 新增        | `unresolved::funcName`      | —                                |
| `EdgeCalls`                 | Resolver         | 修改        | `unresolved::funcName`      | `<Function/Method node ID>`      |
| `EdgeImports`               | Parser           | 新增        | `unresolved::import::path`  | —                                |
| `EdgeImports`               | Resolver         | 修改        | `unresolved::import::path`  | `<File/Module node ID>`          |
| `EdgeExtends`               | Parser           | 新增        | `unresolved::TypeName`      | —                                |
| `EdgeExtends`               | Resolver         | 修改        | `unresolved::TypeName`      | `<Type/Interface node ID>`       |
| `EdgeImplements`            | Parser           | 新增        | `unresolved::InterfaceName` | —                                |
| `EdgeImplements`            | Resolver         | 修改        | `unresolved::InterfaceName` | `<Interface node ID>`            |
| `EdgeImplements`            | Resolver (Infer) | **新增**    | —                           | `<Type> → <Interface>`           |
| `EdgeReferences`            | Parser           | 新增        | `unresolved::*`             | —                                |
| `EdgeReferences`            | Resolver         | 修改/升级     | `unresolved::*`             | `<Function/Method/Type node ID>` |
| `EdgeArgOf`                 | Parser           | 新增        | `<Function/Method node ID>` | —                                |
| `EdgeArgOf`                 | Dataflow         | **删除+新增** | `<Function node ID>`        | `<KindParam node ID>`            |
| `EdgeReturnsTo`             | Parser           | 新增        | `with unresolved From`      | —                                |
| `EdgeReturnsTo`             | Dataflow         | **删除+新增** | `From = caller func`        | `From = callee func`             |
| `EdgeDependsOnModule`       | Resolver         | **新增**    | —                           | `<File> → <Module>`              |
| `EdgeMemberOf`              | Parser           | 新增        | `<phantom type ID>`         | —                                |
| `EdgeMemberOf`              | Resolver         | 修改        | `<phantom type ID>`         | `<canonical type ID>`            |
| `EdgeMemberOf`              | Resolver (ext)   | **新增**    | —                           | `<Symbol> → <ExternalModule>`    |
| `EdgeConsumes/EdgeProvides` | Contract         | **新增**    | —                           | `<Symbol> → <KindContract>`      |
