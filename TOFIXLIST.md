# codeindex TOFIXLIST

本清单基于 `testdata-indexer` 当前分析结果整理，优先处理“已解析但目标错误”的问题，其次处理覆盖统计失真和未解析残留。

## 已完成

| ID | 状态 | 内容 | 验收 |
| --- | --- | --- | --- |
| F1 | done | 修复 Java 诊断测试把 `UNRS::` 误判为 resolved，以及 From/调用点匹配不准的问题 | Java 诊断不再输出虚假的 100% resolved |
| F2 | done | 修复 Java/Kotlin `Runtime.getRuntime().exec(...)` 误解析到本地 `VulnParent.exec` | `TestIndexer_RuntimeExecDoesNotSelfResolve` 通过 |
| F3 | done | 实现 receiver-aware resolver：带 `receiver_type` 的方法调用不回退到本地同名方法 | `go test ./resolver3 -count=1` 通过 |
| F4 | done | 补 Java/Kotlin `Runtime.exec` 等标准库 builtin 映射 | Runtime 调用解析为 builtin 节点 |
| F5 | done | 修复 PHP `(new VulnChild())->run($cmd)` 误解析到 `InterfaceImpl.run` | `TestIndexer_PHPNewReceiverDoesNotResolveToSiblingOverride` 通过 |

## 推荐下一步

### P0-1 明确未注册语言的支持状态

- 问题：`dart`、`groovy`、`ruby`、`scala` testdata 目录存在，但当前测试报告显示 0 节点/0 边，容易造成语言覆盖统计失真。
- 影响：`TestIndexer_AllLanguages` 仍然 PASS，会让测试矩阵误以为这些语言已经被索引。
- 建议：
  - 检查 `parser/tsmgr` 是否注册这些语言 extractor。
  - 若短期不支持，在 all-language 测试矩阵中显式标注 unsupported，并断言 unsupported 是预期状态。
  - 若要支持，优先补最小 extractor 注册与 file/type/function/calls 基础节点。
- 验收：
  - unsupported 语言不再以“0 节点 PASS”混入正常覆盖统计。
  - 或新增 extractor 后，至少能生成 file/type/function/calls 基础图。

### P0-2 给 testdata-indexer 增加错误边硬断言

- 问题：历史报告中多个错误边只出现在日志和人工分析里，测试没有失败。
- 影响：后续改 resolver/parser 时容易回归。
- 建议优先断言：
  - Java/Kotlin/PHP 已修错误边保持不回归。
  - Go `RunByInterface` 不应错误解析到 `common.VulnChild.Run`。
  - TS/PHP/Python 继承/实现边不应同时残留 unresolved 和 resolved 重复边。
- 验收：
  - 每类已知错边都有独立 regression test。
  - 断言使用 `basetypes.IsUnresolvedTarget` 和 `SourceFile + Line + target symbol`，避免日志式模糊判断。

### P1-1 增强 receiver-aware resolver 的继承兼容

- 问题：当前 receiver-aware resolver 只做精确 `TypeName == receiver_type` 匹配。
- 影响：如果 extractor 给 `$this->exec()` 或子类 receiver 补了类型，继承自父类的方法可能无法解析。
- 建议：
  - 在 `resolver3` 建立 `extends` / `implements` 类型关系索引。
  - receiver 类型为子类时，允许匹配父类方法。
  - 仍保持 receiver 类型为硬约束，不能回退到无关同名方法。
- 验收：
  - `receiver_type=VulnChild` 的 `exec` 可解析到 `VulnParent.exec`。
  - `receiver_type=Runtime` 仍不会解析到本地 `VulnParent.exec`。

### P1-2 补 TS/PHP/Python 相对导入与继承/实现去重

- 问题：报告显示 TS/PHP/Python 的 `extends` / `implements` 仍存在 `UNRS` 残留或重复边。
- 影响：继承图不干净，会影响 receiver 方法解析、接口调度和调用链。
- 建议：
  - 统一相对路径 import/require/from-import 的路径归一规则。
  - resolver 成功解析继承/实现边后，清理同一调用点或同一关系上的 unresolved 残留。
  - 为 PHP `require_once __DIR__ . '/common/VulnChild.php'`、TS `import ... from './...'`、Python `from common...` 分别加回归。
- 验收：
  - `InterfaceImpl extends VulnChild` 只保留 resolved 边。
  - `InterfaceImpl implements VulnRunner` 只保留 resolved 边。

### P1-3 修复 Go 接口调度目标偏差

- 问题：报告指出 Go `RunByInterface` 当前可能解析到 `common.VulnChild.Run`，源码实际赋值为 `cmd_exec.InterfaceImpl{}`。
- 影响：业务主链路调用图出现错误实现，属于高风险“已解析但目标错误”。
- 建议：
  - 从短变量/赋值表达式提取 concrete type。
  - 对 interface receiver 调用优先使用局部 concrete assignment。
  - 不确定时保留候选集合或 unresolved，避免猜到兄弟/父类方法。
- 验收：
  - `RunByInterface` 调用优先解析到 `InterfaceImpl.Run`。
  - 不产生到 `VulnChild.Run` 的错误边。

### P2-1 扩展多语言标准库和安全 sink builtin 映射

- 问题：`system`、`execSync`、`Process.Start`、`String.equals`、Rust `Command::new().arg().spawn()` 等仍存在 unresolved 或链式调用断裂。
- 影响：安全 sink 识别和跨语言调用链不完整。
- 建议：
  - 在 `parser/langmeta/builtin` 中按语言补充常见标准库和命令执行 sink。
  - resolver 对 builtin/external 生成稳定 synthetic node。
  - 优先顺序：命令执行 sink > HTTP/server entry > 字符串/集合常用方法。
- 验收：
  - 关键 sink 不再错误解析到本仓库同名方法。
  - 可接受解析为 builtin/external；不强求全部解析到源码节点。

### P2-2 为非 Go 语言补 parser-only 与 resolver diff 快照

- 问题：当前只有 Go 有 resolver diff，其他语言主要依赖最终 JSON，难以追踪 parser 到 resolver 的变化。
- 影响：分析报告无法精确说明某条边是 parser 发错、resolver 误改，还是最终图去重导致。
- 建议：
  - 抽象现有 Go diff helper，支持按语言生成 parser-only、resolved、diff 三类 artifacts。
  - 对 Java/Kotlin/PHP/TS/Python 优先启用。
- 验收：
  - 每个重点语言都有 parser-only 和 resolved diff。
  - 报告能定位新增、删除、升级和错误升级边。

## 当前推荐顺序

1. P0-1：明确 Dart/Groovy/Ruby/Scala 支持状态，先修测试覆盖统计失真。
2. P0-2：补更多错误边硬断言，先把已知风险锁住。
3. P1-1：实现 receiver-aware 继承兼容，为 `$this` 和子类继承调用打基础。
4. P1-3：修 Go interface dispatch 错误目标。
5. P1-2：补 TS/PHP/Python import 与继承/实现去重。
6. P2-1：扩标准库/sink builtin 映射。
7. P2-2：补多语言 parser/resolver diff artifacts，提升后续分析效率。
