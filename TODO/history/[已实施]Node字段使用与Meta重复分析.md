# Node 字段使用与 Meta 重复分析及处理方案

状态：已实施
日期：2026-08-21

## 1. 目标

分析 `parser/basetypes.Node` 各字段的实际用途，识别与 `Node.Meta` 的重复或替代关系，并统一节点数据的权威来源。

本方案采用一次性收敛方式。开发阶段不考虑历史数据库兼容，数据库将直接重建，因此不保留旧格式回退和兼容迁移代码。

## 2. 总体结论

- 当前 `Node` 结构字段均存在实际用途，不建议直接删除核心字段。
- `Node` 结构字段应作为规范化、可查询和可持久化数据的唯一权威来源。
- `Meta` 只保存扩展属性、语言特有信息和临时上下文，不再复制结构化字段。
- `MetaRepoPrefix`、`MetaWorkspaceID`、`MetaProjectID`、`MetaScopeID` 属于重复数据，应停止写入和读取。
- `MetaLanguage`、`MetaEcosystem`、`MetaSource` 与对应结构字段语义不同，不能简单删除。
- `MetaTypeName` 目前没有明确的生产用途，应在全仓确认后删除。

## 3. Node 字段分析

| Node 字段                  | 实际用途               | 与 Meta 的关系                     | 处理建议              |
|--------------------------|--------------------|--------------------------------|-------------------|
| `ID`                     | 节点主键、图查询、边关联和节点身份  | 无等价 Meta 替代                    | 必须保留              |
| `Kind`                   | 节点类型分类、查询和 ID 生成   | Meta 无法稳定替代                    | 必须保留              |
| `Name`                   | 符号名称、搜索和展示         | 无等价 Meta 替代                    | 必须保留              |
| `QualName`               | 全限定名称、符号解析和展示      | 无等价 Meta 替代                    | 必须保留              |
| `FilePath`               | 文件定位、索引和来源追踪       | 无等价 Meta 替代                    | 必须保留              |
| `StartLine` / `StartCol` | 节点起始位置             | 无等价 Meta 替代                    | 必须保留              |
| `EndLine` / `EndCol`     | 节点范围、展示和定位         | 使用频率较低，但仍有定位价值                 | 保留                |
| `Language`               | 语言过滤、解析和 DTO 输出    | `MetaLanguage` 是上下文或契约信息，语义不同  | 必须保留              |
| `Source`                 | 判断节点来源及外部节点        | `MetaSource` 内容混杂，不能作为规范替代     | 保留                |
| `RepoPrefix`             | 仓库隔离、节点 ID 和查询过滤   | `MetaRepoPrefix` 与其重复          | 字段保留，移除 Meta 重复值  |
| `PkgName`                | 包或模块归属和符号解析        | 无稳定 Meta 替代                    | 必须保留              |
| `WorkspaceID`            | 工作区边界和数据隔离         | `MetaWorkspaceID` 与其重复         | 字段保留，移除 Meta 重复值  |
| `ProjectID`              | 项目边界和查询过滤          | `MetaProjectID` 与其重复           | 字段保留，移除 Meta 重复值  |
| `ScopeID`                | 作用域识别、查询和旁路数据关联    | `MetaScopeID` 与其重复             | 字段保留，移除 Meta 重复值  |
| `TypeName`               | 类型归属、成员解析和身份判定     | `MetaTypeName` 不是有效替代，且疑似无实际使用 | 字段保留，清理无用 Meta 常量 |
| `Ecosys`                 | 生态系统区分、外部节点和事件节点身份 | `MetaEcosystem` 表示模块上下文，语义不同   | 必须保留              |
| `ArgCount`               | 可调用节点匹配、重载区分和身份    | 无等价 Meta 替代                    | 保留                |
| `Meta`                   | 扩展属性、语言特有信息和临时上下文  | 不应替代已有结构化字段                    | 保留并限制职责           |

## 4. Meta 重复与语义分类

| Meta 键            | 分类      | 当前问题                            | 处理方案                      |
|-------------------|---------|---------------------------------|---------------------------|
| `MetaRepoPrefix`  | 直接重复    | 与 `Node.RepoPrefix` 双写，可能产生不一致  | 删除写入和读取逻辑                 |
| `MetaWorkspaceID` | 直接重复    | 与 `Node.WorkspaceID` 双写，可能产生不一致 | 删除写入和读取逻辑                 |
| `MetaProjectID`   | 直接重复    | 与 `Node.ProjectID` 双写，可能产生不一致   | 删除写入和读取逻辑                 |
| `MetaScopeID`     | 直接重复    | 与 `Node.ScopeID` 双写，可能产生不一致     | 删除写入和读取逻辑                 |
| `MetaLanguage`    | 语义不同    | 主要承载合约、事件或上下文语言                 | 保留，不作为 `Node.Language` 替代 |
| `MetaEcosystem`   | 语义不同    | 主要表示模块或导入生态信息                   | 保留，不作为 `Node.Ecosys` 替代   |
| `MetaSource`      | 内容混杂    | 可能包含来源补充信息或临时标记                 | 保留，但禁止承载规范化 `Node.Source` |
| `MetaTypeName`    | 使用极少或无用 | 不能替代 `Node.TypeName`，生产引用不明确    | 全仓确认后删除                   |
| `MetaSignature`   | 存储映射    | 用于 SQLite 对 Meta 数据的提升存储        | 保留，不属于 Node 字段替代问题        |
| `MetaVisibility`  | 存储映射    | 用于 SQLite 对 Meta 数据的提升存储        | 保留，不属于 Node 字段替代问题        |
| `MetaDoc`         | 存储映射    | 用于 SQLite 对 Meta 数据的提升存储        | 保留，不属于 Node 字段替代问题        |

## 5. 推荐处理方案

### 5.1 统一权威来源

以下字段作为唯一权威来源：

```text
Node.RepoPrefix
Node.WorkspaceID
Node.ProjectID
Node.ScopeID
Node.Language
Node.Source
Node.Ecosys
Node.TypeName
```

`Node.Meta` 不得再保存这些字段的镜像值。

### 5.2 一次性修改节点构造流程

修改 `ApplyParserContextToNode` 及相关节点构造逻辑：

1. 直接填充 Node 结构字段。
2. 删除同步写入 `MetaRepoPrefix`、`MetaWorkspaceID`、`MetaProjectID`、`MetaScopeID` 的代码。
3. 不增加“字段为空时从 Meta 回退”的兼容逻辑。
4. 如果解析过程需要传递上下文，使用 `ParserContext` 等专用结构，不借用 `Node.Meta`。

### 5.3 修改所有消费者

全仓替换以下读取方式：

| 旧读取方式             | 新读取方式              |
|-------------------|--------------------|
| `MetaRepoPrefix`  | `Node.RepoPrefix`  |
| `MetaWorkspaceID` | `Node.WorkspaceID` |
| `MetaProjectID`   | `Node.ProjectID`   |
| `MetaScopeID`     | `Node.ScopeID`     |
| `MetaTypeName`    | `Node.TypeName`    |

重点检查节点前缀处理、作用域校验、节点查询、ID 生成、持久化和旁路索引代码。

### 5.4 删除无用定义

对 `MetaTypeName` 执行全仓引用检查：

- 无生产代码引用时，删除常量及相关死代码。
- 如果仍存在有效上下文语义，应重新命名为明确的上下文键，禁止继续伪装成 `Node.TypeName`。

## 6. 不采用的方案

### 保留双写并增加同步校验

不采用。双写会持续增加数据不一致风险，也会让调用方无法判断哪个值可信。

### 运行时从 Meta 回退到结构字段

不采用。项目明确不考虑历史数据，回退逻辑会掩盖新代码仍在生成旧格式的问题。

### 删除 Node 结构字段、全部改用 Meta

不采用。这样会损失类型约束、查询效率、身份稳定性和持久化清晰度。

## 7. 实施顺序

1. 全仓搜索上述 Meta 键的读写点。
2. 修改所有读取方，改用 Node 结构字段。
3. 删除节点构造阶段的重复 Meta 写入。
4. 删除 `MetaTypeName` 无效定义及死代码。
5. 增加 Meta 重复键禁止生成的测试。
6. 验证 SQLite 持久化和重新加载结果。
7. 执行格式化、编译和相关测试。

## 8. 测试与验收标准

### 单元测试

- ParserContext 能正确填充 `RepoPrefix`、`WorkspaceID`、`ProjectID`、`ScopeID`。
- 节点创建后 Meta 不包含四个作用域重复键。
- `Node.TypeName` 能满足类型归属和成员解析需求。
- `MetaLanguage`、`MetaEcosystem`、`MetaSource` 的既有语义不受影响。

### 集成测试

- 节点写入 SQLite 后重新读取，结构字段保持一致。
- 节点 ID、作用域过滤、节点查询不依赖重复 Meta。
- 重新构建数据库后，不产生旧格式重复键。

### 验收条件

- 生产代码不再读取或写入四个重复作用域 Meta 键。
- 不存在结构字段为空时从旧 Meta 回退的逻辑。
- Node 结构字段仍覆盖所有核心查询、身份和持久化需求。
- 相关测试通过，且新建数据库的数据格式统一。

## 9. 相关代码位置

- `parser/basetypes/node.go`
- `parser/basetypes/callable_identity.go`
- `parser/basetypes/node_id.go`
- `parser/basetypes/parser_context_apply.go`
- `codeindex/graph/graph_sqlite/schema.go`
- `codeindex/graph/graph_sqlite/query_nodes.go`
- `parser/basetypes/const_meta_symbol.go`
