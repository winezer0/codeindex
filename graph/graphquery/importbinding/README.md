# 导入绑定查询

本包是 `ImportBinding` 的只读查询与投影辅助层，不写入 binding，也不建立新的导入解析权威。

主要能力：

- 根据文件节点推导完整代码作用域，并通过 `ScopedImportBindingReader` 返回稳定、去重的 binding；
- 按完整 `CodeScope + FilePath` 批量选择 source File owner；
- 按 `UnitID` 批量选择 canonical owner，优先级固定为 File、Package、Module；
- 同一优先级存在多个候选时返回 `ambiguous`，不静默选择；
- 按完整 Scope、文件、`ImportSiteID` 和 import path 生成稳定的语句级分组；
- 关系投影委托给 `parser/basetypes/importrelation`：普通导入按 site 合并且不携带任意单 binding 名称，re-export 保留符号粒度；
- 多目标冲突统一投影为 `ambiguous` 并返回稳定候选集合；
- 按作用域查询 code unit 内的符号。

所有 owner 查询都会先校验完整 `CodeScope` 身份。批量结果、候选和分组均稳定排序；相同路径或 UnitID 不会跨 Scope 合并。缺少 `ImportSiteID` 的 binding 会被语句分组拒绝。
