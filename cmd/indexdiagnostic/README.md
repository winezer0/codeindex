# 外部索引性能基准

默认目标为 GitHub 上 `enola-labs/enola` 的固定提交 `3095dbdfefbf61c5a91e33d865c6ecbf237f60ba`。完整源码、构建产物和数据库均存放在仓库外的用户 LocalAppData；首次获取后复用缓存，不把目标项目加入 CodeIndex 或 Vulndemo。

## 当前版本测量

在 workspace 根目录执行：

```powershell
powershell -NoProfile -File .\codeindex\cmd\indexdiagnostic\run-enola-baseline.ps1
```

`-CacheRoot` 和 `-OutputRoot` 可指定仓库外目录；输出目录必须不存在。缓存使用 `enola-<commit>-lf`，关闭 Git 换行转换，拒绝脏文件、被忽略的额外文件和非 LF 文本。缓存命中时不访问网络；首次 clone 或未持有固定提交时需访问 GitHub。失败保留 `baseline.json` 和已生成的运行证据，不重置本地修改或覆盖旧样本。

### 独立的无 Semantic 基线

默认模式继续使用原生配置，启用 Semantic 和 GoAnalysis。追加 `-NoSemantic` 可建立独立基线，显式关闭 `EnableSemanticPhase`、`EnableGoAnalysis`、`EnableLSP` 和 `EnableSCIP`；Resolver、契约处理、发布及完整性检查仍执行，不等同于只计单文件AST解析。完整值流等其他选项保持原生默认值。

```powershell
powershell -NoProfile -File .\codeindex\cmd\indexdiagnostic\run-enola-baseline.ps1 -NoSemantic
```

`run.ps1` 也支持该开关。模式经诊断专用环境变量 `CODEINDEX_DIAGNOSTIC_NO_SEMANTIC` 传入，脚本显式设置并在退出时恢复环境，避免继承外部残留值。`environment.json`、`baseline.json` 记录选择，`summary.json` 的 `AnalysisConfig` 记录实际请求模式及四项开关。选择无Semantic时，runner要求二进制确认全部关闭；不支持该模式的旧二进制会被拒绝，须使用相同诊断入口重新构建双方。产品索引默认值不变。

两版性能比较必须使用相同模式；无Semantic结果另存独立输出目录，不替换或直接汇总历史启用Semantic的结果。关闭后仍可能出现零耗时的`semantic_enrichment`空操作进度事件，不能仅凭事件名称判断Provider被启用。先核对实际配置，再结合执行记录与完整性结果验收。

摘要同时保留`FailedFiles`、`FileErrors`、`QuarantinedFiles`和`SkippedFiles`，避免有界质量样本未收录失败文件时丢失具体原因。`FileErrors`也包含partial文件的语法错误，不能仅凭列表非空判为提取失败，应结合`FailedFiles`和质量中的failed状态分类。这些字段在计时结束后采集；文件提取失败导致的事实减少不能计为性能收益，即使数据库完整性检查通过也须排除该样本。

## 两版 CodeIndex 对比

`-BaselineModuleRoot` 接收独立、洁净的 CodeIndex `92cb7846981c4ec1652cb302ce7d940ed65bd667` 工作树。其相邻 `parser`、`semantic` 目录须指向与当前工作区相同的依赖，或显式准备同一份依赖快照。Windows 可在外部构建目录建立目录 junction；创建时不得覆盖已有目录。主工作区无需切换分支。

旧提交的依赖锁定早于当前 Parser 的 processkit 依赖。需在外部目录复制其 `go.mod`、`go.sum`，分别命名为 `baseline.mod`、`baseline.sum`，加载根目录 `script/go-workspace-environment.ps1` 并初始化 Go 环境后，在旧 CodeIndex 目录设置 `GOWORK=off`，执行 `go mod tidy "-modfile=<绝对路径>/baseline.mod"`。检查差异并保存依赖身份；`-BaselineModFile` 将该独立锁文件交给只读构建，不修改旧提交。不同依赖组合只能解释为已记录组合下的 CodeIndex 对比。

```powershell
powershell -NoProfile -File .\codeindex\cmd\indexdiagnostic\run-enola-baseline.ps1 `
  -BaselineModuleRoot '<外部目录>\codeindex' `
  -BaselineModFile '<外部目录>\baseline.mod'
```

依次运行 B1、O1；两个版本共享同一源码路径、默认索引请求、75% CPU 配额、12 GiB Job 提交内存上限以及固定 Go 缓存。每个样本单独构建，拥有独立数据库。构建不计入索引计时；运行前后检查构建输入与源码字节。`-Profile` 只用于单版本诊断，不能混入正常对比。

每次正常测量先各运行一个样本；仅当波动、异常或验收需要时补充样本。不清空系统文件缓存，采样 CPU 会遗漏短命进程，采样工作集也不是 Job 提交内存。不同阶段可嵌套，阶段耗时不能相加。报告须说明样本数、运行顺序和缓存条件，不由单样本推断统计显著收益。

`measure.ps1` 支持复用已固定 SHA256 的二进制补测，调用方须另行验证相同源码与构建身份。脚本将可执行文件路径解析为 Windows 绝对路径后进行完整路径匹配，支持正斜杠、相对路径和空格；不会采集其他目录的同名进程。`resources.json` 的 `SampledProcessCount=0` 表示没有匹配到进程，空 CPU 和零采样内存属于缺失数据，不能视为实际用量；worker 摘要中的 Job 峰值是独立指标。路径匹配、进程隔离及失败后的环境恢复可用 `measure_test.ps1` 定向验证。

若首轮语义增强包含首次依赖获取或缓存热身，应保留原样本并补测。可以复用 `run.ps1 -Root <同一源码> -ModuleRoot <旧版CodeIndex> -BuildModFile <同一modfile> -OutputRoot <新目录> -Trial B2`，独立记录补测的源码、构建与资源证据，再用 `compare.py` 比较 B2/O1。不得将首轮和补测无条件合并为同一缓存条件的中位数。

## 证据与结果核对

- `baseline.json`：上游 commit/tree、精确字节清单哈希、文件规模、各样本终态。
- `B1/`、`O1/`：`environment.json`、`build-manifest.json`、`source-manifest.json`、`acceptance.json`、二进制，以及 `results/<trial>/` 下的摘要、事件、资源采样和 SQLite 数据库。
- `comparison.json`：两版均成功后由 Python 标准库脚本 `compare.py` 生成。比较完整节点、边、导入、常量、候选和诊断表，保留数组顺序，只规范 JSON 对象键序并重映射 SQLite 自增边 ID。另检查 SQLite 完整性、外键及图端点。

比较器也核对文件索引记录。发现无效 UTF-8 的 SQLite TEXT 时保留其原始字节和类型，并单独报告列及数量，不使用替换字符掩盖差异。只读验证使用 64 MiB 页面缓存及最多 2 GiB 内存映射；这些设置仅用于计时结束后的 Python 验证，不改变索引测量的 SQLite 配置。

可以单独重做只读验证：

```powershell
python .\codeindex\cmd\indexdiagnostic\compare.py `
  '<输出>\B1\results\B1\codeindex.sqlite' `
  '<输出>\O1\results\O1\codeindex.sqlite' `
  --output '<输出>\comparison.json'
```

事实不一致会在比较文件中列明；比较脚本仅在完整性校验失败时非零退出，不能把“运行被接受”解释成“所有事实相等”。质量指标仍须结合摘要中的失败文件、partial、诊断、截断和具体关系复核。旧 inott-epg-go 记录仅作为不同输入下的历史参考。

### 真实图发布回放诊断

可对仓库外已完成的当前契约数据库执行只读回放；这是带计时/剖析的后端诊断，不是正常完整索引基准。先按项目规范初始化Go工作区环境，再在根目录执行：

```powershell
$env:CODEINDEX_PUBLICATION_REPLAY_DB = '<外部已完成目录>/codeindex.sqlite'
$env:CODEINDEX_PUBLICATION_REPLAY_PROFILE = '<外部目录>/replay-cpu.pprof'
go test ./codeindex/graph/graph_sqlite -run '^TestPublicationReplayDiagnostic$' -v -count=1 -timeout=15m
```

源数据库以只读快照加载，目标在测试临时目录；profile文件必须不存在。没有指定源数据库时该手动诊断跳过。阶段包含节点、新边、重复边、索引恢复及finish/commit；不包含源加载、最终Close和Indexer外层规范化。Finish会再次检查索引恢复。使用`go tool pprof -list=insertEdgeLocked <profile>`查看规范化、查找、元数据及SQL调用的累计CPU时间；`replay_phase`标签可区分候选回放阶段。CPU时间不等同于墙钟，剖析样本不得混入正常性能对比。

### 固定 Phase 2 图的阶段重放

`indexer/TestStageReplayDiagnostic` 在外部源码上只执行一次解析和 Phase 2，保留原生元数据类型及 pending dataflow，再为各轮创建独立图和待处理存储。保留 pending 存储原始顺序，顺序参与输入指纹；不能按哈希排序，因为同一位置候选证据的处理顺序可能影响保留字段。跨构建的图、类型、源码、pending 内容与顺序指纹必须全部一致，否则拒绝性能比较。重复输出及最终普通索引完整事实也必须一致。它直接调用生产的只读会话、Phase3ResolveGraphReport 和完整 shadow Drain；发布的准备克隆、SQLite 打开、最终审计和 Close 均不计入发布阶段计时。

先按根规范初始化固定 Go 缓存，在根目录执行以下命令；输出父目录须存在，指定输出目录须不存在且位于源码之外：

```powershell
$env:CODEINDEX_STAGE_REPLAY_ROOT = '<固定外部源码目录>'
$env:CODEINDEX_STAGE_REPLAY_OUTPUT = '<外部证据父目录>/replay-B1'
$env:CODEINDEX_STAGE_REPLAY_REPEATS = '2'
$env:CODEINDEX_STAGE_REPLAY_PROFILE = '1' # 额外采集一次 snapshot-profile，不混入普通重放
 go test ./codeindex/indexer -run '^TestStageReplayDiagnostic$' -v -count=1 -timeout=45m
```

捕获阶段显式使用进程内解析，关闭 Semantic/GoAnalysis/LSP/SCIP，4 个解析 worker，排除测试源码；捕获不计时。每个测量前后各做两次边界 GC，均在计时之外，以分开观察阶段分配和存活堆。replay.json 记录该差异、配置、完整原始字节/类型/数组顺序指纹及不变性状态；不能把这些诊断时间直接当作完整 worker 成绩。publication-N.sqlite 保留用于既有完整事实比较脚本。缺少显式环境输入或处于 -short 时此大型手动诊断跳过，普通重放辅助单元测试始终保留。

仅有数据库文件不代表成功：必须有状态为 completed 且两个不变性检查通过的 replay.json。阶段库可以复用 compare.py 的 table_facts/graph_checks 做八表核对；其 CLI 还要求普通索引的摘要和资源文件，不直接适用于阶段库。


### 跨版本共享固定输入

在已有阶段工具上，可把一次 Phase 2 捕获保存到仓库外，再让基线和候选二进制读取同一份产物。以下环境变量须与上节的 ROOT、OUTPUT、REPEATS 配合使用；先按根规范初始化 Go 环境。

```powershell
# 捕获一次；SAVE 和 OUTPUT 都必须是不存在的外部目录。
$env:CODEINDEX_STAGE_REPLAY_SAVE = '<外部目录>/artifact'
$env:CODEINDEX_STAGE_REPLAY_INPUT = ''
$env:CODEINDEX_STAGE_REPLAY_CAPTURE_ONLY = '1'
go test ./codeindex/indexer -run '^TestStageReplayDiagnostic$' -v -count=1 -timeout=45m

# 后续基线、候选均使用同一 artifact，各自指定新的 OUTPUT。
$env:CODEINDEX_STAGE_REPLAY_SAVE = ''
$env:CODEINDEX_STAGE_REPLAY_INPUT = '<外部目录>/artifact'
$env:CODEINDEX_STAGE_REPLAY_CAPTURE_ONLY = ''
go test ./codeindex/indexer -run '^TestStageReplayDiagnostic$' -v -count=1 -timeout=45m
```

SAVE 与 INPUT 互斥。省略 CAPTURE_ONLY 时，保存后立即从产物重新加载再测量；CAPTURE_ONLY 只捕获，不生成阶段计时报告。完成的输入目录必须有状态为 completed 的 manifest.json 和通过 SHA256 校验的 records.gob；不完整目录不可使用。传输按行写入，显式保留原始字符串字节、标量类型、候选数组顺序、nil/空容器及 pending 原序。未知动态类型或结构布局会拒绝恢复，不能改用通用 JSON 容器掩盖类型差异。

INPUT 模式不重新解析或执行 Phase 2；从相同源码重建并校验 Phase 0 可观察上下文、配置与文件清单，所有加载、哈希、克隆及校验均在计时之外。源码、分析契约、图/类型/pending 内容及顺序均须匹配。replay.json 的 ArtifactHash 同时涵盖清单和数据文件，前后检查不变。产物保留值和类型，不承诺跨行对象共享或 map 容量；两版都必须从同一产物加载，不与直接捕获图的时间混算。它是显式测试输入，不是生产缓存或跨契约迁移机制。


### 元数据复制与所有权诊断

`TestMetaOwnershipDiagnostic` 检查固定 Phase 2 图中 `CloneMeta` 支持复制的容器、根 map 大小及字段类型，单独测量节点和边元数据复制。先初始化 Go 环境，再指定仓库外的新输出目录：

```powershell
$env:CODEINDEX_META_OWNERSHIP_ROOT = '<固定外部源码目录>'
$env:CODEINDEX_META_OWNERSHIP_OUTPUT = '<外部目录>/meta-loaded'
$env:CODEINDEX_META_OWNERSHIP_INPUT = '<外部目录>/artifact'
go test ./codeindex/indexer -run '^TestMetaOwnershipDiagnostic$' -v -count=1 -timeout=30m
```

INPUT 为空时重新捕获 Phase 2，用新的 OUTPUT 独立运行，以核查序列化前的实际共享关系；捕获、加载和统计不计时。metadata.json 记录分布、两次 CloneMeta 测量、图/源码不变性及产物身份。地址仅用于单次诊断内的容器计数，不写入报告或用作图事实身份。slice 计数只匹配相同动态类型及相同起始地址的非空切片，不是完整的重叠区间检测。

计数覆盖 CloneMeta 当前支持的深拷贝容器；其他原生类型按现有返回行为记录，不据此认定它们不可变或允许扩大共享。节点/边及同一模型内的不同字段都有独立可写语义，即使源容器共享，也不能直接以源 map 地址缓存复制结果。计时只包含逐对象 CloneMeta，不是完整快照、Resolver 或整项目成绩；加载图和直接捕获图的时间分别记录，不当作优化前后对照。没有显式输入或处于 short 模式时该大型诊断跳过，普通计数/隔离回归仍运行。
