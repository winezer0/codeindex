# Indexer Scope 模型

> 本文档是 Node 和 Edge 身份域（scope）的单一设计基线。任何涉及 `WorkspaceID`、`ProjectID`、`RepoPrefix`、`Node.ID`、
`Edge.From` 或 `Edge.To` 的变更都必须遵循这些规则。禁止使用字符串前缀拼接或遗留格式兼容。

## 1. 最终 Scope 模型

```text
WorkspaceID
    -> RepoPrefix
          -> ProjectID
                -> FilePath
                      -> NodeKind + Name + Position
```

| 字段               | 域（Scope） | 含义                       | 来源                                                                                            |
|------------------|----------|--------------------------|-----------------------------------------------------------------------------------------------|
| `WorkspaceID`    | 工作空间     | 完整工作空间的稳定标识符，跨仓库匹配的边界    | `--workspace` 或稳定的工作空间根目录 slug                                                                |
| `RepoPrefix`     | 复合仓库命名空间 | `逻辑名称                    | workspace 相对规范化 realpath`，用于区分同名仓库                                                            | 显式 CLI 值或仓库探测结果 + workspace root |
| `ProjectID`      | 物理项目     | 仓库内部的物理项目根目录。一个仓库可包含多个项目 | 按文件向上检测 `go.mod`、`package.json`、`composer.json`、`Cargo.toml`、`pyproject.toml`、`pom.xml` 等标记文件 |
| `FilePath`       | 文件       | 仓库相对路径的源文件路径             | 解析器输入                                                                                         |
| `NodeKind`、名称、位置 | 符号       | 文件内的符号标识                 | 解析器 AST 提取                                                                                    |

`RepoPrefix` 和 `ProjectID` 是不同的维度。单个仓库可以包含多个物理项目；仓库移动后相对 realpath 改变，必须重新索引。

```text
workspace-a
??? platform-repo                 (RepoPrefix = platform-repo)
    ??? services/order-api        (ProjectID = order-api)
    ??? services/payment-api      (ProjectID = payment-api)
    ??? tools/migrate             (ProjectID = migrate)
```

## 2. 解析器与索引器边界

### 解析器：局部规范标识

解析器仅拥有可从源代码中可靠提取的信息：

```text
FilePath, NodeKind, Name, QualName, PkgName, TypeName, Method,
StartLine, StartCol, Language, Ecosys, and ArgCount.
```

解析器可以输出无 scope 的规范 ID，例如：

```text
NODE::[function]::[run]::[src/main.go]::[10]::[1]::[Language:go]
UNRS::[method]::[run]::[]::[-1]::[-1]::[Language:go]
```

解析器不得猜测 `WorkspaceID`、`ProjectID` 或 `RepoPrefix`。禁止手动拼接 `NODE::`、`UNRS::` 或遗留闭包后缀。所有 Node ID 和
Edge.To 值必须通过 `Node.InitID`、`Node.NodeID`、`ToNode.ToNodeID`、NodeEmitter 或 MakeEdge 创建。

### 索引器：最终图身份

索引器是唯一的 scope 注入边界。在解析器返回 `ExtractionResult` 之后、调用 `graph.AddBatch` 之前，索引器必须：

1. 确定 WorkspaceID、RepoPrefix 和 ProjectID。
2. 重建每个 Node.ID。
3. 构建 `oldID -> newID` 映射。
4. 重写 Edge.From 和 Edge.To。
5. 重写辅助 ID，如 `ConstValues[].NodeID`。
6. 仅在所有 ID 均为规范且 scope 完整后，才持久化结果。

不要在 ID 进入图存储后修复它们。

## 3. 规范 ToNode 规则

`ToNode` 必须支持以下 scope 字段：

```go
WorkspaceID string
ProjectID   string
RepoPrefix  string
```

当 scope 可用时，规范 ID 应包含它：

```text
NODE::[function]::[run]::[src/main.go]::[10]::[1]::[WorkspaceID:workspace-a]::[RepoPrefix:platform-repo]::[ProjectID:order-api]
```

规范的未解析目标使用相同的 scope：

```text
UNRS::[method]::[run]::[]::[-1]::[-1]::[WorkspaceID:workspace-a]::[RepoPrefix:platform-repo]::[ProjectID:order-api]
```

每个新字段必须在以下所有位置实现：

```text
ToNode struct
Node.InitID 和 Node.NodeID
ToNode 编码
ToNode 解析
严格规范校验
往返测试（round-trip tests）
```

## 4. 身份 Scope 注入

用结构化的身份 scope 注入器替换现有的字符串前缀实现 `applyRepoPrefix`。

### 重建 Node.ID

```go
oldID := node.ID
node.WorkspaceID = scope.WorkspaceID
node.ProjectID = detectProjectID(node.FilePath)
node.RepoPrefix = scope.RepoPrefix
node.InitID()
oldToNew[oldID] = node.ID
```

### 重写 Edge.From

```go
if newID, ok := oldToNew[edge.From]; ok {
    edge.From = newID
}
```

### 重写 Edge.To

按以下顺序处理：

1. 若 Edge.To 匹配 `oldID -> newID`，直接替换。
2. 若 Edge.To 是规范已解析的 ToNode，解析它，注入缺失的 scope，调用 `ToNodeID`。
3. 若 Edge.To 是规范未解析的 ToNode，保留未解析字段，注入调用方 scope，调用 `ToNodeID`。
4. 根据外部节点策略处理外部节点、内置节点和依赖目标。
5. 禁止为遗留格式或畸形目标拼接字符串。在索引器边界统一规范化一次，或拒绝输入。

禁止以下模式：

```go
node.ID = prefix + node.ID
edge.To = prefix + edge.To
strings.TrimPrefix(id, "UNRS::")
strings.Contains(id, "::UNRS::")
```

## 5. ProjectID 解析

ProjectID 是文件和节点级别的值，不是必须的 RepoConfig 值。

解析顺序：

```text
1. 保留节点已有的 Node.ProjectID。
2. 根据 Node.FilePath 检测物理项目根目录。
3. 使用检测到的项目根目录名称或基于工作空间的稳定 slug。
4. 对于没有 FilePath 的目标，继承当前文件或调用方的 ProjectID。
5. 若无法确定值，使用文档化的稳定回退值并记录日志。绝不可使用机器相关的绝对路径。
```

项目标记文件包括：

```text
go.mod
package.json
composer.json
Cargo.toml
pyproject.toml
pom.xml
```

## 6. 无 FilePath 的节点

### 本地合成节点和未解析节点

例如未解析的函数或方法、文件级模块、路由、配置、合约和本地事件。它们继承调用方或当前解析文件的 scope：

```text
WorkspaceID = 当前工作空间
ProjectID   = 调用方或当前文件的项目
RepoPrefix  = 当前仓库的名称|workspace 相对规范化 realpath
```

### 外部依赖和内置节点

例如标准库符号、npm 包、Maven 模块、Composer 包和内置函数。它们不得被转换为本地已解析节点。

改用 ToNode 的外部字段：

```text
Ecosys, PkgName, Version, ImportType, Language
```

WorkspaceID 可用于图查询隔离。通常不应为外部定义编造 ProjectID 和本地 RepoPrefix 的值。

## 7. 遗留格式策略

以下属于遗留或无效格式，与正常路径不兼容：

```text
UNRS::<name>
<repo>::UNRS::<name>
import::<path>
ext::<target>
dep::<target>
external-call::<ecosystem>::<path>
owner#closure@+<offset>
repo/NODE::...
repo/UNRS::...
```

迁移中的输入可在索引器 scope 注入器中被规范化一次。不要将回退兼容性散布到图存储、解析器传递或语义提供程序中。

## 8. 强制测试矩阵

| 用例                | 必须验证项                                |
|-------------------|--------------------------------------|
| 单仓库单项目            | Node ID 被正确重建                        |
| 同一工作空间内多仓库        | 不同的 RepoPrefix 值产生不同的 ID             |
| 同一仓库内多物理项目        | 不同的 ProjectID 值产生不同的 ID              |
| 不同的工作空间           | 不同的 WorkspaceID 值产生不同的 ID            |
| 无 FilePath 的未解析目标 | 继承调用方 scope                          |
| 当前批次中的已解析 Edge.To | 使用 oldID -> newID 映射                 |
| 外部或内置目标           | 外部语义保持不变；不编造本地已解析身份                  |
| 遗留 ID             | 仅在注入边界被拒绝或规范化                        |
| 往返测试              | ToNode -> ID -> ToNode 保留所有 scope 字段 |

测试必须使用硬编码数据，并比较完整的规范字符串，而不仅仅是数量或前缀。

## 9. 实现顺序

```text
1. 在 ToNode 中添加 WorkspaceID 和 ProjectID
2. 实现编码、解析、严格校验和往返测试
3. 在 Node.InitID 和 Node.NodeID 中包含这些字段
4. 实现索引器身份 scope 注入器
5. 移除 Node.ID 和 Edge.To 的字符串前缀拼接
6. 原子性地重写 Node.ID、Edge.From、Edge.To 和 ConstValue.NodeID
7. 迁移未解析、导入和外部遗留协议
8. 运行 parser、codeindex 和语义 ID 相关的测试套件
```

## 10. 不变约束

```text
1. 每个 Node.ID 和 Edge.To 都是由规范 ToNode 生成的 ID
2. 解析器可以省略 scope；索引器必须在插入图之前完成本地 scope
3. RepoPrefix 绝不能通过字符串拼接添加
4. ProjectID 必须从物理项目根目录、文件或调用方上下文中推导
5. WorkspaceID 是跨仓库分组和全局 scope 边界
6. 外部和内置目标不得被编造为本地已解析节点
7. 遗留格式无兼容性要求
```
