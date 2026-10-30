# Python 与 JS/TS 词法作用域实施复查记录

日期：2026-10-23。原复查结论：主干实现及已有全量门禁通过，但发现 4 类未覆盖的语义错误，当时不能认定语义收口。

修复状态：四类缺陷及原七个失败场景现已纳入正式回归并修复，相关完整 race、双存储增量和最终完整工作区全部通过。详见 [修复验收记录]([已实施]Python与JSTS词法缺陷修复验收记录.md)。以下保留修复前的发现及复现证据。

本轮只检查实现，不修改生产代码。此前验收记录中的完整测试通过结果仍有效，但只能证明既有测试断言通过。复查使用临时孤立测试验证边界，7 个子测试失败；临时测试已删除，不留失败测试文件。

## 1. [P1] JS/TS 对未声明全局名字的写入被忽略

位置：`parser/languages/langutils/jsts/lexical_walk.go:180`，`assignmentName`。

复现：`parseInt = x=>x; parseInt('1');`，JavaScript 和 TypeScript 均返回 `LexicalAbsent`，快照仍为 complete。

原因：仅更新 Builder 中已经存在的绑定；沿父链找不到槽位时直接退出。内置全局 parseInt 具有运行时绑定，并且可以被赋值覆盖，不应因为源码没有声明就证明其未被改变。`lexicalBuiltinShadow` 将 absent 作为允许内置回退的依据，因此该场景存在确认错误内置目标的风险。

建议：将对外部/全局名字的写入记录为位置相关的证据；至少保持 unknown，禁止将修改后的调用确认为原内置。同时覆盖无条件写入、条件写入和延迟函数中的写入，并验证写入前的调用不受无关污染。

## 2. [P1] JS/TS 计算属性方法名错误进入参数环境

位置：`parser/languages/langutils/jsts/lexical_scopes.go:15`，`callable`。

复现：`const o = { [parseInt('1')](parseInt){} };`，JavaScript 和 TypeScript 均返回 `LexicalUninitialized`，而此处应查找外层名字（没有外层声明时为 absent，允许内置）。

原因：函数范围覆盖整个 method_definition，参数槽位也在该范围内可见；计算属性名在创建对象/类时求值，不处于方法调用的参数环境。当前 traversal 未将方法名独立放回外层环境。

影响：合法的内置或外层导入调用被错误判为参数 TDZ。建议分别处理计算属性名、参数默认表达式、函数体的求值环境，并补充对象方法和类方法对照。

## 3. [P2] JS/TS 实例字段初始化错误按类定义位置判断 TDZ

位置：`parser/languages/langutils/jsts/lexical_scopes.go:85`，`class`。

复现：`class C { field = parseInt('1'); } let parseInt=x=>x; new C();`，JavaScript 和 TypeScript 均返回 `LexicalUninitialized`。

原因：类所有子节点共享普通类范围，实例字段初始值没有独立的延迟求值环境。实际初始值在实例创建时执行；示例中的 parseInt 在 new C 之前已初始化。没有调用时序证明时应保持 unknown，不能按字段源码位置断言 TDZ。

建议：区分实例字段初始值、静态字段/静态块和计算字段名，避免把全部字段统一标记为立即或延迟求值。

## 4. [P2] Python 属性名误判为 global/nonlocal 前的名字使用

位置：`parser/languages/python/lexical/classification.go:165`，`validateDirective`。

复现：

```python
def f():
    obj.len()
    global len
    len('1')
```

该源码可由 Python 正常编译，但 extractor 将整个文件快照标记为 incomplete，诊断为 `Python directive follows a name use`。

原因：检查所有同文本 identifier，未区分 attribute 的属性名与独立名字读取。`obj.len` 的 len 不参与当前代码块 len 的符号分类。

影响：一个合法属性访问导致整文件词法查询退化为 unknown，连带抑制其他内置与导入选择。建议按 identifier 的语法角色校验，补充属性名、关键字参数名与真实名字读取的正反例。

## 验证证据

临时测试使用 JavaScript/TypeScript/Python 正式 Extractor，直接断言 `LexicalIndex.Lookup` 与 `LexicalSnapshot.Complete`，不是复制适配器算法。固定缓存、CGO 与工作区环境由 `script/go-workspace-environment.ps1` 初始化。

命令：`go test -timeout 5m ./languages/langutils/jsts -run '^TestReviewProbe$' -count=1`，结果 7 个子测试失败：前三类各覆盖 JS、TS，第四类覆盖 Python。两种 JS 适配器的实际状态分别为 absent、uninitialized、uninitialized；Python 完整性为 false。

补充运行时校验：Node 执行全局覆盖得到 `local:1`；计算方法名得到属性键 `1`；实例字段得到 `local:1`。Python `compile(..., 'exec')` 接受上述 global 示例。

本轮没有重跑约 22 分钟的完整工作区，因为没有生产代码修改。修复以上问题后，需要将复现场景纳入正式回归，再重新执行相关包、双存储增量与完整工作区验收。此前 `[已实施]` 方案的归档结论需要在这些缺口修复后重新确认。
