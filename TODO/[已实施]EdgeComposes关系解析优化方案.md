# EdgeComposes 关系解析优化方案

## 一、问题原因

Go 的匿名嵌入同时具有结构组合和方法提升语义：

```go
type InterfaceImpl struct {
    VulnChild
}
```

Parser 将其记录为：

```text
InterfaceImpl --composes--> VulnChild
```

当 `InterfaceImpl` 调用 `VulnParent` 的方法时，如果 resolver 只检查 `EdgeExtends` 和 `EdgeImplements`，就无法沿 Go 匿名嵌入链查找方法，最终可能退化为 `text_matched` 或生成 synthetic target。

此外，测试边复制逻辑曾清空全部 `Edge.Meta`，导致 `receiver_type` 等解析证据丢失，使独立 resolver 无法恢复接收者类型。

## 二、当前现状

当前实现已经包含以下临时支持：

- 无包限定且带 `receiver_type` 的调用优先进行接收者解析；
- 使用 `isGoEmbeddedRelation` 识别部分 Go `EdgeComposes`；
- 将识别出的 Go 嵌入关系加入 `typeParents`；
- 测试复制边时保留 `Meta`；
- 已增加 Go 多级嵌入方法解析测试。

当前链路可以解析为：

```text
InterfaceImpl
    -> VulnChild
    -> VulnParent
    -> Exec
```

但当前实现仍属于“用组合关系辅助继承查询”的过渡方案。

## 三、造成的问题

### 1. 事实关系和语言语义混合

`EdgeComposes` 是图中的结构事实，表示组合或嵌入；方法提升则是语言规则。将二者直接合并到 `typeParents`，会把“拥有/嵌入”近似成“继承”。

例如：

```go
type Order struct {
    Address Address
}
```

```text
Order --composes--> Address
```

这只表示 `Order` 拥有一个 `Address`，不表示 `Order` 是 `Address`，也不应自动继承 `Address` 的方法。

### 2. `isGoEmbeddedRelation` 语言边界固定

当前函数只处理 Go。这不会破坏其他语言，因为其他语言原本主要通过 `EdgeExtends` 和 `EdgeImplements` 参与方法解析；但未来 Rust trait、PHP trait、C# delegation 等语义不会自动获得支持。

### 3. 仅使用父类型集合无法完整表达 Go 方法集

Go 方法提升还涉及：

- 当前类型方法覆盖嵌入类型方法；
- 多个嵌入类型提供同名方法时产生歧义；
- 指针和值接收者的方法集不同；
- 多级嵌入递归查找；
- 跨包和作用域解析。

简单的 `embeddedParents[child] = parent` 无法表达这些规则。

### 4. 依赖节点结构猜测语义

当前逻辑依赖“Go 类型节点 → Go 字段节点”的结构判断。如果 parser 改变字段节点生成方式，或者其他组合关系采用相同节点形态，resolver 可能误判。

### 5. 弱边可能与强边并存

解析成功后，如果只新增一条强 `EdgeCalls`，而不升级或删除同一调用点的旧弱边，就可能同时存在：

```text
text_matched EdgeCalls
ast_resolved EdgeCalls
```

这会污染质量统计和调用图查询。

## 四、第一性原理结论

应严格分离四层职责：

```text
EdgeComposes       = 结构事实
语言语义标记       = 是否具有方法提升
Method Set         = 某类型实际可调用的方法集合
EdgeCalls          = 调用点解析后的最终事实
```

因此：

- `EdgeComposes` 不应转换成 `EdgeExtends`；
- 不应把所有 `EdgeComposes` 放入通用 `typeParents`；
- 方法提升应由语言专用的 Method Set 计算负责；
- resolver 应升级原始调用边，而不是长期保留弱边和强边两条记录。

## 五、推荐解决方案

### 方案一：保留 `EdgeComposes` 为事实边

继续持久化 `EdgeComposes`，因为它是结构关系事实，不是纯查询派生边。

不建议为了减少数据库边类型而删除它，也不建议把它伪装成 `EdgeExtends`。

### 方案二：Parser 明确标记方法提升语义

对于 Go 匿名嵌入，建议增加明确元数据：

```go
Meta["composition_kind"] = "embedded"
Meta["promotes_methods"] = true
```

普通命名字段、Shape 关系和其他组合事实不设置该标记。

如果 parser 能长期保证“只有匿名嵌入才产生该类 `EdgeComposes`”，也可以先复用现有结构，但应将这一约束写入 parser 测试和文档。

### 方案三：拆分显式关系索引和方法集索引

`typeParents` 只处理：

```text
EdgeExtends
EdgeImplements
```

新增语言语义层，例如：

```go
type MethodSetIndex struct {
    DirectMethods   map[TypeID][]MethodID
    EmbeddedTypes   map[TypeID][]EmbeddedType
}
```

Go receiver lookup 的顺序为：

```text
当前类型的直接方法
→ 匿名嵌入类型的方法集
→ 嵌入类型继续递归查找
→ imported symbol
→ synthetic fallback
```

该层需要处理方法覆盖、方法歧义、指针接收者和多级嵌入，而不是简单地递归 `typeParents`。

### 方案四：按语言提供方法集适配器

建议拆分为：

```text
buildExplicitTypeRelations()
buildGoMethodSet()
buildRustTraitMethodSet()
buildPHPTraitMethodSet()
```

未来新增语言时，只增加对应语言适配器，不扩大 `isGoEmbeddedRelation` 的判断范围，也不把全部 `EdgeComposes` 统一视为继承。

### 方案五：统一嵌入类型解析

嵌入类型解析应按以下顺序获取：

1. 已解析字段节点的 `MetaFieldType`；
2. 已解析字段节点的 `Name`；
3. `ToNode.TypeName`；
4. `ToNode.Name`。

统一处理：

- `common.VulnChild`；
- `*VulnChild`；
- 未解析目标；
- 泛型和类型包装；
- 包名、作用域和项目身份。

类型匹配应优先使用完整类型身份，避免只按短类型名匹配造成同名冲突。

### 方案六：按调用点升级和去重

解析成功后，应升级原始调用边。调用点身份建议使用：

```text
From + Kind + SourceFile + Line + Column
```

不能只使用 `From + To + Kind`，因为同一个函数中可能有多个不同调用点。

解析流程应保证：

1. 原始弱边通过 `ReindexEdge` 改写目标；
2. 更新 `Origin` 和 `Confidence`；
3. 删除同一调用点的旧弱边；
4. 最终一个调用点只保留一条权威 `EdgeCalls`。

测试复制边时，应保留必要的语义元数据，但不应无条件复制 resolver 临时元数据。建议提供专用测试复制函数，仅保留 `receiver_type`、`receiver`、`callee` 等解析输入字段。

## 六、实施顺序

1. 为 Go 匿名嵌入增加明确语义标记或固化 parser 约束；
2. 将 `typeParents` 限制为 `EdgeExtends` 和 `EdgeImplements`；
3. 新增 Go 专用 Method Set 索引；
4. 实现直接方法、嵌入方法、覆盖和歧义处理；
5. 统一嵌入类型名称、作用域和包身份解析；
6. 将调用解析改为原边升级，清理同调用点弱边；
7. 将测试边复制改为保留必要输入元数据；
8. 根据实际语言模型评估 Rust trait、PHP trait 等适配器；
9. 更新 resolver、parser 和图关系文档。

## 七、测试矩阵

至少覆盖：

- Go 单层匿名嵌入；
- Go 多级嵌入；
- 跨包嵌入；
- 指针匿名嵌入；
- 接口嵌入；
- 当前类型方法覆盖嵌入方法；
- 多个嵌入类型同名方法的歧义；
- 普通命名字段不产生方法提升；
- 同名但无关系的类型不能误匹配；
- 包限定标准库调用不受接收者优先级调整影响；
- 其他语言的 `EdgeExtends` / `EdgeImplements` 行为不变；
- 同一调用点弱边被强边升级后不重复保留。

## 八、验收标准

- `EdgeComposes` 仍作为结构事实边保存；
- `EdgeComposes` 不被伪装成 `EdgeExtends`；
- `typeParents` 不混入普通组合关系；
- Go 匿名嵌入调用可解析到真实方法节点；
- 普通字段不会触发方法提升；
- 方法覆盖、歧义和指针方法集符合 Go 语义；
- 其他语言现有继承和实现解析不回归；
- Go 测试数据的 `text_matched` 弱边预算保持为零；
- 同一调用点最终只保留一条权威 `EdgeCalls`。

## 九、实施结果

- Parser 为匿名嵌入输出组合类型、方法提升和指针嵌入 metadata，并保留限定类型的包别名。
- Resolver 使用真实类型节点 ID 构建独立方法集索引，不再伪造同包父类型或污染 `typeParents`。
- 跨包目标通过文件级导入绑定解析；明确嵌入路径可跨包提升，但未解析或歧义目标不会参与方法集。
- 方法集遍历区分值嵌入、指针嵌入和值/指针接收者，并保留最短深度覆盖和同深度歧义规则。
- 单元测试及 Parser → SQLite → Resolver 端到端测试覆盖跨包、同名隔离、未解析目标和指针方法集矩阵。

## 十、后续优化实施

- `EdgeComposes` 的目标绑定已接入 Resolver 主流程，与方法集索引共用同一类型解析入口。
- 组合目标无法解析时保留原边，并写入 `resolver_reason`、候选数量和候选 ID，区分未解析与歧义。
- 方法集跨包绑定仅接受精确文件或目录导入路径，不再按导入路径末段、文件名或包名猜测目标。
