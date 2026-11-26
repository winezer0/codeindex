# Resolver 真实项目解析质量与成本评估

## 1. 评估范围

- 数据集：`mgsast/testdata`。
- 动态分派：11 种语言基础 fixture，以及 Java 反射项目、Go 安全项目、DVWA、TypeScript 后端/导入/遮蔽场景，共 17 组。
- 跨业务调用：Java、Go、Python、TypeScript 的 Controller/Service/Repository 类跨文件链路，共 8 条期望调用边。
- 指标：resolved、unresolved、ambiguous、candidate edge/count/max、candidate metadata bytes、dynamic
  boundary/candidate、receiver/import/workspace evidence。
- 评估命令：

  ```powershell
  go test ./testdata-indexer -run 'TestIndexer_(BusinessChainEvaluation|DynamicDispatchEvaluation)' -count=1 -v
  ```

## 2. 结果

### 2.1 跨业务调用

| 语言         | Confirmed | Candidate | Unresolved | Wrong | Missing | Forbidden |
|------------|----------:|----------:|-----------:|------:|--------:|----------:|
| Java       |         2 |         0 |          0 |     0 |       0 |         0 |
| Go         |         2 |         0 |          0 |     0 |       0 |         0 |
| Python     |         2 |         0 |          0 |     0 |       0 |         0 |
| TypeScript |         2 |         0 |          0 |     0 |       0 |         0 |

总计 8/8 确定解析，未发现漏报、错误绑定或禁连命中。

### 2.2 动态分派与候选成本

- 17 组评估共识别 15 条动态边。
- Java 真实反射项目保留 6 条无界运行时边界；DVWA 保留 6 条未知回调边界。
- TypeScript 后端保留 1 条动态边和 2 个有界候选；直接导入场景保留 1 个精确候选；导入遮蔽场景不产生候选。
- 全部评估图合计 490 条候选边、492 个候选、255,378 字节候选 metadata；单边最大候选数为 2，单边最大 metadata 为 1,095 字节。
- DVWA 占 471 条候选边和 244,166 字节，约 1.36 KB/源码文件；其单边候选上限为 1，未出现无界候选增长。

## 3. 数据驱动结论

首次尝试只让 crossrepo finalize 忽略同仓库候选。复测后候选边数量没有下降，DVWA 单边最大候选由 3 增至 19，候选 metadata 由约
254 KB 增至约 261 KB。进一步定位发现，local resolver 的调用候选过滤错误保留了同名字段、类型等非 callable 节点，crossrepo
的全局缓存只是事后将候选重新限制为 function/method。

最终修复将 callable 约束迁入通用调用候选过滤，并规定后续 provider 只能与已有候选取交集、不能用不相交集合覆盖旧证据；随后
crossrepo 才能安全排除同仓库候选。DVWA 候选边由 492 降至 471，候选数由 512 降至 471，metadata 由 253,952 降至 244,166
字节，单边最大候选由 3 降至 1。

当前数据未发现需要继续增加语言特例的漏报或误报，也未发现无界候选或异常单边 metadata。因而本轮不实施独立 UNRS 表、候选边持久化、浏览器
JavaScript 深层动态调用或通用 C/C++ points-to。

## 4. 后续门禁

- 跨业务链任一语言出现 confirmed 下降、wrong/missing/forbidden 非零时阻断合并。
- 动态边不得被改写为确定调用；TypeScript 导入遮蔽不得产生候选。
- 单边候选数超过当前上限 2 或单边 candidate metadata 明显超过 1,095 字节时，必须先分析证据来源再增强。
- 项目总候选成本仅用于趋势比较，不能脱离文件数和调用边数设固定阈值。
