# TODO LIST — 功能补全（基于 codeindex-0.0.1 精确对比）

## 对比方法
- 旧代码库: `codeindex-0.0.1/`（已确认文件列表）
- 新代码库: `codeindex/`（contracts3/ resolver3/ indexer3/）
- 逐一对比每个旧文件的迁移状态

## 迁移状态总览

### contracts2 → contracts3 ✅ 基本完成
- ✅ contract.go（Contract/Registry/Extractor）→ contracts3/contract.go
- ✅ matcher.go → contracts3/matching/match.go（简化版）
- ✅ synthesize.go → contracts3/synthesis/synthesize.go
- ✅ parser_bridge.go → contracts3/synthesis/synthesize.go（内联）
- ✅ helpers.go → contracts3/helpers.go
- ✅ normalize.go → contracts3/normalize.go
- ✅ extractor_registry.go → contracts3/contract.go
- ✅ codescan: http/grpc/graphql/handlerbind/thrift → contracts3/codescan/
- ✅ cfgscan: openapi/gomod/drupal/play/filebased → contracts3/cfgscan/
- ✅ matching: wrapper/routeprefix/routeguard/binding/endpoint → contracts3/matching/

### resolver2 → resolver3 ⚠️ 部分完成
- ✅ resolver.go（UNRS核心）→ resolver3/resolver.go
- ✅ passes/infer.go → resolver3/passes/infer.go
- ✅ passes/builtins.go → resolver3/passes/builtins.go
- ✅ imports/relative.go → resolver3/imports/relative.go（含NPM+workspace）
- ✅ imports/module.go → resolver3/imports/module.go
- ✅ crossrepo/resolve.go → resolver3/crossrepo/resolve.go（简化版）
- ⚠️ passes/resolve.go（420行核心管线）→ 降级为简化版

### enhance → resolver3/contracts3 ⚠️ 部分完成
- [x] concurrency/ → resolver3/concurrency.go
- [x] modules/ → contracts3/cfgscan/modules/
- [x] tsalias/ tsaliasutil/ → resolver3/tsalias/ resolver3/tsaliasutil/
- [x] entrypoints/ → entrypoints/（新包，接入 indexer3.parseSingleFile）

---

## P0 — 必须补全（核心功能差距）

- [x] `contracts3/contract.go` — 补全 Registry 方法：`ByID`, `Count`, `ByTypeAndRole`, `ByRepo`, `BySymbol`, `ByWorkspace`, `AllWorkspaces`, `AllIDs`, `Clear`, `EvictRepo`, `AddAll`, `AddAllScoped`
- [x] `contracts3/matching/match.go` — 恢复 RPC 跨 IDL 配对（gRPC↔Thrift canonical join）
- [x] `contracts3/matching/match.go` — 恢复 workspace/project 隔离匹配逻辑
- [x] `resolver3/passes/bare_name_bind.go` — 实现 `BindBareNames()`（裸名作用域绑定）
- [x] `resolver3/passes/external_calls.go` — 实现 `SynthesizeExternalCalls()`（外部调用占位节点）

## P1 — 精度提升（已全部实现）

- [x] `resolver3/passes/speculative.go` — 推测性分发解析（ResolveSpeculativeDispatch）
- [x] `resolver3/passes/rebind_receivers.go` — 接收者类型重解析（ResolveMethodCallRebind）
- [x] `resolver3/passes/file_edges.go` — 文件级边物化编排（RunFileAttributionPasses）
- [x] `resolver3/passes/resolve_guard.go` — 跨包调用守卫（GuardCrossPackageCalls）
- [x] `resolver3/imports/gate.go` — `HasLanguage()` / `NodesByKindLang()`
- [x] `resolver3/resolver.go` — 接线所有新 passes（BindBareNames/RebindReceivers/SynthesizeExternalCalls/InferImplements/InferOverrides）

## P2 — 可选/低优先级

- [x] `resolver3/passes/cpp_overload.go` — C++ 重载解析（ISO C++ 规则，ResolveCppOverload）
- [ ] `resolver3/passes/resolve_cache.go` — 解析缓存（新架构无 ResolveContext，不需要）
- [x] `entrypoints/` — 入口点检测（Alembic/Next.js/ASP.NET/Spring，接入 indexer3）

## 已确认不需要迁移（初版分析有误）

- ❌ ~~contracts2/validate.go~~ — 旧代码没有此文件（来自上游 gortex-0.57.0，非 codeindex-0.0.1）
- ❌ ~~contracts2/snapshot_shapes.go~~ — 任何版本都不存在
- ❌ ~~contracts2/inline_envelope_shapes.go~~ — 任何版本都不存在
- ❌ ~~resolver2/synth/registry.go~~ — 被 parser P2 处理器替代（架构决策）
- ❌ ~~resolver2/framework/plugins/~~（11文件）— 被 parser P2 处理器替代（架构决策）

## 已完成 ✅

- [x] contracts3 三层架构搭建（codescan/cfgscan/synthesis/matching）
- [x] 10 个 regex/config 提取器迁移
- [x] enhance/modules/ 迁移到 contracts3/cfgscan/modules/
- [x] enhance/concurrency/ 迁移到 resolver3/concurrency.go
- [x] enhance/tsalias/ + tsaliasutil/ 迁移到 resolver3/
- [x] indexer3 完整基础设施（phase0/pipeline/walk/contracts/dataflow/coverage/prefixer/transform/shadow/tsalias_resolve）
- [x] resolver3 UNRS 核心解析 + import→module 链接
- [x] imports.ResolveModuleLinks()
- [x] 旧包全部删除（contracts2/resolver2/indexer/enhance）
- [x] 998 个测试通过（2 个预存在于 graph_store/graph_memory）
