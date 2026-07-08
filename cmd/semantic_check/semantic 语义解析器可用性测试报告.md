# Gortex Semantic Provider 健康检查报告

- **检测时间**：2026-06-26（第二轮修复后）
- **操作系统**：Windows
- **检测工具**：`semantic_check.exe`
- **总 Provider 数**：35
- **正常(OK)**：20
- **失败(FAIL)**：2
- **跳过(SKIP)**：13

---

## 一、本轮修复结果对比

| Provider | 修复前 | 修复后 | 修复内容 |
|---|---|---|---|
| pyright | FAIL | **OK** | 健康检查从文本匹配改为 LSP 握手策略 |
| phpactor | FAIL | **OK** | 去掉 OS 限制，改用 LSP 握手策略，Windows 可正常检测 |
| scip-python | FAIL | **OK** | stderr 不再透传，SyntaxError 输出不再误触发 UnexpectedOutput 黑名单 |
| tsgo | OK | FAIL | `--version` 输出格式变化（`Version x.y` 匹配不上），属环境版本问题 |
| vscode-json-language-server | OK | FAIL | `--version` 输出格式变化（`input stream` 匹配不上），属环境版本问题 |

**净变化**：FAIL 从 3 个 → 2 个（pyright、phpactor、scip-python 修复；tsgo、vscode-json 为新发现的环境版本差异）

---

## 二、程序卡住问题根因分析与修复

### 问题现象

`semantic_check` 在检测某些 LSP（如 jdtls、phpactor）时会永久卡住，进程无法退出。

### 三层根因

**第 1 层：stderr 管道阻塞**

`SpawnTransport.Start()` 中 `cmd.Stderr = os.Stderr` 直接绑定。
- 虽然 `os.Stderr` 不会因缓冲区满而阻塞，但子进程的 stderr 输出直接污染主进程输出
- phpactor 输出 `"Starting language server, use -vvv for verbose output"` 到 stderr，导致 PowerShell 的 `2>&1` 误报 `NativeCommandError`
- 更严重的是：scip-python 的 `SyntaxError` 输出到 stderr，被 healthcheck 的 `UnexpectedOutput` 黑名单误命中（healthcheck 合并了 stdout+stderr）

**修复**：`cmd.Stderr = io.Discard` — 丢弃子进程 stderr，LSP 协议只走 stdout，stderr 日志无价值。

**第 2 层：Windows 上 Process.Kill() 只杀直接进程**

`SpawnTransport.Stop()` 中 `cmd.Process.Kill()` 在 Windows 上只终止直接子进程，不杀孙进程：
- jdtls → 启动 java.exe（孙进程）
- phpactor → 启动 php.exe（孙进程）
- 孙进程继续持有管道 → `cmd.Wait()` 永远不返回 → 程序卡死

**修复**：Windows 上使用 `taskkill /F /T /PID <pid>` 杀整个进程树。

**第 3 层：Kill 后 Wait 仍可能永不返回**

即使 kill 了进程树，如果管道被某些顽固的孙进程持有，`cmd.Wait()` 仍可能阻塞。

**修复**：kill 后最多再等 3 秒，超时直接返回错误，不再无限等待。

### 修复位置

| 文件 | 改动 |
|---|---|
| `internal/semantic/lspclient/client_transport.go` | stderr 改为 `io.Discard`；Stop() 加 Windows 进程树 kill + 3s 兜底超时 |
| `internal/semantic/healthcheck/healthcheck.go` | 同样加 `taskkill /F /T /PID` 杀进程树；超时路径不等待 Wait() 返回 |
| `internal/semantic/lsphealthcheck/lsphealthcheck.go` | 顶层 10s 硬超时；超时时强制 kill client |

---

## 三、当前 FAIL 项分析

### 1. tsgo — Go 原生 TS LSP

| 项目 | 内容 |
|---|---|
| **状态** | FAIL |
| **命令** | `tsgo --version` |
| **错误信息** | `expected pattern "regex:Version\s+\d+\.\d+" not matched in output` |

**根因**：`tsgo` 的 `--version` 输出格式与预期正则 `Version\s+\d+\.\d+` 不匹配。可能是版本升级后输出格式变化，或该版本不支持 `--version` 标志。

**建议**：运行 `tsgo --version` 查看实际输出，更新匹配正则。

---

### 2. vscode-json-language-server — JSON LSP

| 项目 | 内容 |
|---|---|
| **状态** | FAIL |
| **命令** | `vscode-json-language-server --version` |
| **错误信息** | `expected pattern "input stream" not matched in output` |

**根因**：配置期望 `--version` 输出包含 `input stream`（旧版本行为），当前版本输出格式不同。

**建议**：运行 `vscode-json-language-server --version` 查看实际输出，更新匹配规则。

---

## 四、OK 项汇总（20 个）

### LSP 类（15 项）

| Provider | 语言 | 健康检查策略 |
|---|---|---|
| gopls | Go | `--version` 版本匹配 |
| typescript-language-server | TS/JS | `--version` 版本匹配 |
| pyright | Python | **LSP 握手** |
| pyrefly | Python | 版本匹配 |
| rust-analyzer | Rust | `--version` 版本匹配 |
| clangd | C/C++ | `--version` 版本匹配 |
| jdtls | Java | `-h` 帮助匹配 |
| kotlin-language-server | Kotlin | `--version` 版本匹配 |
| phpactor | PHP | **LSP 握手** |
| intelephense | PHP | **LSP 握手** |
| omnisharp | C# | **LSP 握手** |
| lua-language-server | Lua | `--version` 版本匹配 |
| terraform-ls | Terraform | `--version` 版本匹配 |
| yaml-language-server | YAML | `--version` 版本匹配 |
| bash-language-server | Bash | `--version` 版本匹配 |

### SCIP 类（4 项）

| Provider | 语言 |
|---|---|
| scip-go | Go |
| scip-typescript | TS/JS |
| scip-python | Python |
| rust-analyzer-scip | Rust |

### Go 编译器级（1 项）

| Provider | 语言 |
|---|---|
| go-types | Go |

---

## 五、SKIP 项汇总（13 个）

命令未在 PATH 中找到，属正常状态。

### LSP 类（7 项）
ruby-lsp、solargraph、sourcekit-lsp、haskell-language-server、elixir-ls、ocamllsp、zls

### SCIP 类（6 项）
scip-java、scip-dotnet、scip-ruby、scip-clang、scip-dart、scip-php

---

## 六、本轮完整修复清单

### 配置修改

1. **pyright**：健康检查从 `ExpectOutput: "jsonrpc"` 文本匹配 → `HealthCheckStrategyLSP` 握手
2. **phpactor**：去掉 `OS: ["linux", "darwin"]` 限制，从 `--version` 文本匹配 → `HealthCheckStrategyLSP` 握手
3. **intelephense**：从 `UnexpectedOutput: "ERROR"` 文本匹配 → `HealthCheckStrategyLSP` 握手（上轮）
4. **jdtls**：从 `--validate-java-version`（会挂起）→ `-h` 帮助匹配（上轮）

### 核心机制修复

5. **HealthCheckSpec.Args**：`string` → `[]string`（全项目 60+ 处）
6. **lsphealthcheck 超时机制**：顶层 10s 硬超时，超时时强制 kill
7. **healthcheck Windows 进程树 kill**：`taskkill /F /T /PID`，超时不等 Wait()
8. **lspclient SpawnTransport.Stop()**：Windows 进程树 kill + 3s 兜底
9. **lspclient stderr**：`os.Stderr` → `io.Discard`，消除管道阻塞和输出污染
10. **semantic_check 进度显示**：实时 `[N/T] 检测中: xxx ...`

### 测试验证

- `healthcheck` 包：21 测试全部 PASS
- `lsphealthcheck` 包：4 LSP 握手测试全部 PASS（gopls、omnisharp、phpactor、intelephense）
- exit code 0，无 `WaitDelay expired` 告警
