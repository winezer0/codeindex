# SQLite 空间基线

在完整索引生成后，只读采集空间、行数、索引和输入契约：

```powershell
go run ./cmd/codeindex-storage -db <index.sqlite> > storage.json
go run ./cmd/codeindex-storage -db <index.sqlite> -samples 50 > storage-with-timings.json
```

- 报告包含主库/WAL 大小、页数、空闲页、表行数、索引名称，以及 `dbstat` 对象占用和比例；不支持 `dbstat` 时明确报告原因。
- 表行数、页信息和索引契约在同一个读取事务内采集；文件大小在其后采样，报告通过 `collected_at` 和 `filesystem_sampled_at` 区分时间。正常只读连接使用 `mode=ro`，能够读取仍在 WAL 中的已提交数据。需要比较空间时，应固定 checkpoint/VACUUM 条件。
- `indexed_scopes` 保存已索引的 Git 修订、工作区指纹和分析契约。构建提供 VCS 信息时，同时输出统计工具的代码版本。
- `unattributed_bytes` 是数据库逻辑大小扣除 `dbstat` 对象页之和，可能包括空闲页等开销；WAL 不算作额外的有效图数据。
- `-samples` 为各代表性查询输出首次读取耗时、稳定读取的 P50/P95 和查询计划。重复读取按至少 2 ms 的批次测量后折算单次耗时，降低 Windows 计时粒度的影响。首次耗时可能低于计时器分辨率而为 0。
- 首次读取不代表清除了操作系统缓存；此命令也不测量完整 Resolver、索引过程峰值内存或并发写入性能。完整流水线数据应结合索引器已有性能报告保存。
- 命令不执行 checkpoint、VACUUM、建索引或数据迁移；缺失数据库、过期契约和统计失败均以非零退出码报告。

## 流水线性能基线

从工作区根目录执行：

```powershell
.\script\storage-baseline.ps1 -Output "$env:TEMP\storage-before.json"
.\script\storage-baseline.ps1 -Output "$env:TEMP\storage-after.json" -Baseline "$env:TEMP\storage-before.json"
```

输入使用 Git 文件清单（已跟踪及未忽略的新文件），排除测试生成的 SQLite、WAL、SHM 等忽略产物；基准复制与摘要使用相同源文件范围。固定 `go-sec-code` 输入、单 worker、SQLite 磁盘后端和可选 provider 配置，分别采集完整索引、完整 Resolver 再运行、增量更新、文件删除、双仓库索引和 200 组重复路由归并。每项至少运行 5 次，保存耗时、分配字节和分配次数原始样本；准备输入和数据库不计入单项耗时。

报告另外采集测试子进程的 `PeakWorkingSet64`，每 100 ms 采样一次。它包含测试准备阶段，属于包级进程内存观测，不能当作每项操作的 Go 堆峰值。报告同时保存输入摘要、Go/OS/CPU、代码版本和工作区状态，以及原始日志路径。

比较时拒绝不同输入、配置或运行环境。若某项中位数上升超过 10%，且至少 80% 的当前样本都超过基准中位数的 110%，脚本保存报告并以非零状态退出。首次运行只建立基线，不能据此声称相对历史版本没有退化；空间比较仍使用上面的独立统计命令。
