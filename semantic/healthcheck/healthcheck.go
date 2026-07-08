// Package healthcheck 提供通用的二进制可用性检测工具。
//
// 与 exec.LookPath 仅检查文件存在不同，本包会实际执行二进制并检查输出，
// 可捕获运行时依赖缺失（Java 版本不匹配、Node 模块 SyntaxError 等）。
//
// 典型用法：
//
//	specs := []semtypes.HealthCheckSpec{{Args: "--version", ExpectOutput: "clangd"}}
//	err := healthcheck.Check("clangd", specs)
//
// specs 为空时走默认三级级联探测：
//
//	--version → version 子命令 → 短时启动存活测试
package healthcheck

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/winezer0/codeindex/semantic/lsphealthcheck"
	"github.com/winezer0/codeindex/semantic/semtypes"
)

// Check 执行健康检测。
// 若 specs 非空，依次尝试每个 entry：
//   - command 策略：exec exit 0 → 检查 ExpectOutput/UnexpectedOutput（若设置）
//   - lsp 策略：通过 LSP initialize/initialized 握手判断可用性
//   - ExpectOutput / UnexpectedOutput 支持前缀语法指定匹配模式：
//     "regex:"   正则匹配，如 "regex:gopls v\d+\.\d+"
//     "string:"  子串匹配（显式声明）
//     (无前缀)   默认子串匹配，向后兼容
//   - 两者都空 → exit 0 即视为健康
//
// 若 specs 为空，走默认三级级联探测：--version → version → 短时启动存活测试。
// 返回 nil 表示健康，非 nil 为具体错误信息。
func Check(command string, specs []semtypes.HealthCheckSpec) error {
	return CheckTimeout(command, specs, 3*time.Second, 300*time.Millisecond)
}

// CheckTimeout 带超时控制的健康检测。
// execTimeout: 单次 exec 调用的超时时间
// startGrace: 短时启动存活测试的观察窗口
func CheckTimeout(command string, specs []semtypes.HealthCheckSpec, execTimeout, startGrace time.Duration) error {
	if len(specs) > 0 {
		return checkExplicit(command, specs, execTimeout)
	}
	return checkFallback(command, execTimeout, startGrace)
}

func isOSSupported(supportedOS []string) bool {
	if len(supportedOS) == 0 {
		return true
	}
	for _, os := range supportedOS {
		if os == runtime.GOOS {
			return true
		}
	}
	return false
}

// checkExplicit 按 specs 指定的检测项逐个尝试。
func checkExplicit(command string, specs []semtypes.HealthCheckSpec, timeout time.Duration) error {
	for _, s := range specs {
		if !isOSSupported(s.OS) {
			return fmt.Errorf("%s: unsupported os %s for health check", command, runtime.GOOS)
		}
		switch normalizeStrategy(s.Strategy) {
		case semtypes.HealthCheckStrategyLSP:
			lsp := s.LSP
			if lsp == nil {
				lsp = &semtypes.LSPHealthCheckSpec{}
			}
			args := getCMDArgs(s)
			if err := lsphealthcheck.CheckTimeout(command, args, nil, lsp, nil, timeout); err == nil {
				return nil
			} else {
				return err
			}
		default:
			args, expectOutput, unexpectedOutput := getCMDSpecs(s)
			err := trySpec(command, args, expectOutput, unexpectedOutput, timeout)
			if err == nil {
				return nil
			}
			if errors.Is(err, errUnsupported) {
				continue
			}
			return err
		}
	}
	return fmt.Errorf("%s: all health check strategies failed", command)
}

// getCMDArgs 从 HealthCheckSpec 中提取命令行参数。
func getCMDArgs(s semtypes.HealthCheckSpec) []string {
	if s.CMD != nil {
		return s.CMD.Args
	}
	return nil
}

// getCMDSpecs 从 HealthCheckSpec 中提取 Command 策略的参数。
func getCMDSpecs(s semtypes.HealthCheckSpec) ([]string, string, string) {
	if s.CMD != nil {
		return s.CMD.Args, s.CMD.ExpectOutput, s.CMD.UnexpectedOutput
	}
	return nil, "", ""
}

func normalizeStrategy(strategy semtypes.HealthCheckStrategy) semtypes.HealthCheckStrategy {
	if strategy == "" {
		return semtypes.HealthCheckStrategyCommand
	}
	return strategy
}

// checkFallback 默认三级级联：--version → version → 短时启动
func checkFallback(command string, execTimeout, startGrace time.Duration) error {
	if err := trySpec(command, []string{"--version"}, "", "", execTimeout); err == nil {
		return nil
	}
	if err := trySpec(command, []string{"version"}, "", "", execTimeout); err == nil {
		return nil
	}
	return quickStart(command, execTimeout, startGrace)
}

// trySpec 执行一次命令检测，校验 exit code 和黑白名单。
// 若进程在超时后未退出，会主动 kill 进程并用已捕获的输出做检测。
// Windows 上 kill 后 Wait() 可能无限阻塞（子进程持有管道），
// 因此超时路径直接使用缓冲区输出而不等待 Wait()。
func trySpec(command string, args []string, expectOutput, unexpectedOutput string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, command, args...)

	// 将 stdout 和 stderr 合并写入同一 buffer，避免 Windows .cmd 包装器
	// 的 pipe 重定向问题（cmd.Stderr = cmd.Stdout 无法穿透到孙进程 node.exe）。
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf

	if err := cmd.Start(); err != nil {
		if isUnsupportedArgError(err) {
			return errUnsupported
		}
		return err
	}

	// 取消 Wait() 的阻塞：在 Windows 上，平台层可能在 WaitForSingleObject 前
	// 等待管道关闭；仅用 goroutine + select 避免 Wait 阻塞主流程。
	waitDone := make(chan error, 1)
	go func() {
		waitDone <- cmd.Wait()
	}()

	var waitErr error
	var timedOut bool
	select {
	case waitErr = <-waitDone:
		// 正常退出
	case <-ctx.Done():
		// 超时 → 异步杀进程树，不等待 Wait() 返回
		timedOut = true
		go func() {
			killProcess(cmd)
			// 为 Wait goroutine 提供退出路径，避免永久泄露
			select {
			case <-waitDone:
			case <-time.After(5 * time.Second):
			}
		}()
	}

	output := buf.String()
	argStr := strings.Join(args, " ")

	// 若配置了 ExpectOutput / UnexpectedOutput，优先匹配关键字（不管 exit code）。
	// 很多 LSP 二进制在无 stdio 时 --version 会以非零码退出但输出仍含有效信息。
	hasKeyword := expectOutput != "" || unexpectedOutput != ""

	// ExpectOutput: 支持前缀 regex: / string: / 默认子串
	if expectOutput != "" {
		ok, err := matchPattern(output, expectOutput)
		if err != nil {
			return fmt.Errorf("%s %s: invalid expect pattern %q: %w", command, argStr, expectOutput, err)
		}
		if !ok {
			return fmt.Errorf("%s %s: expected pattern %q not matched in output",
				command, argStr, expectOutput)
		}
	}

	// UnexpectedOutput: 支持前缀 regex: / string: / 默认子串
	if unexpectedOutput != "" {
		ok, err := matchPattern(output, unexpectedOutput)
		if err != nil {
			return fmt.Errorf("%s %s: invalid unexpected pattern %q: %w", command, argStr, unexpectedOutput, err)
		}
		if ok {
			return fmt.Errorf("%s %s: unexpected pattern %q matched in output",
				command, argStr, unexpectedOutput)
		}
	}

	// 关键字已匹配成功（或成功通过黑名单检测），即使 exit code 非 0 也视为健康
	if hasKeyword {
		return nil
	}

	// 没有配置关键字 → exit code 决定成败
	if waitErr != nil && !timedOut {
		if isUnsupportedArgError(waitErr) {
			return errUnsupported
		}
		return fmt.Errorf("%s %s: %w (output: %s)", command, argStr, waitErr, strings.TrimSpace(output))
	}

	return nil
}

// killProcess 强制终止 cmd 启动的进程及其所有子进程。
// 在 Windows 上，Process.Kill() 只终止直接进程，Java 等孙进程会存活并继续持有管道，
// 因此需要额外调用 taskkill /T 杀进程树。
func killProcess(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	pid := cmd.Process.Pid
	if runtime.GOOS == "windows" && pid > 0 {
		// /T = 进程树, /F = 强制
		_ = exec.Command("taskkill", "/F", "/T", "/PID", strconv.Itoa(pid)).Run()
	}
	_ = cmd.Process.Kill()
}

// matchPattern 根据前缀语法选择匹配方式。
//
//	"regex:<expr>" → regexp.MatchString
//	"string:<sub>" → strings.Contains（显式子串）
//	"<anything>"   → strings.Contains（默认子串，向后兼容）
//
// ok 表示模式是否匹配；err 仅在正则编译失败时非 nil。
func matchPattern(output, pattern string) (bool, error) {
	if after, found := strings.CutPrefix(pattern, "regex:"); found {
		re, err := regexp.Compile(after)
		if err != nil {
			return false, err
		}
		return re.MatchString(output), nil
	}
	p := pattern
	if after, found := strings.CutPrefix(p, "string:"); found {
		p = after
	}
	return strings.Contains(output, p), nil
}

// quickStart 短时启动二进制（关闭 stdin），若进程在 grace 时间内不退出则视为健康。
func quickStart(command string, execTimeout, grace time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), execTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, command)
	cmd.Stdin = nil

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("%s: start failed: %w", command, err)
	}

	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()

	select {
	case err := <-done:
		if err != nil {
			return fmt.Errorf("%s exited immediately: %w", command, err)
		}
		return fmt.Errorf("%s exited immediately with code 0", command)
	case <-time.After(grace):
		_ = cmd.Process.Kill()
		<-done
		return nil
	}
}

// errUnsupported 哨兵值：表示二进制启动了但不支持该参数，调用方应尝试下一策略。
var errUnsupported = errors.New("HEALTHCHECK_UNSUPPORTED_ARG")

// unsupportedArgPatterns 匹配"二进制启动了但不支持该参数"的输出模式。
var unsupportedArgPatterns = []string{
	"flag provided but not defined",
	"Connection input stream is not set",
	"unknown option",
	"unrecognized",
	"unrecognized option",
}

// isUnsupportedArgError 判断错误是否仅因工具不支持该参数格式。
func isUnsupportedArgError(err error) bool {
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		return false
	}
	if exitErr.ExitCode() == 2 {
		return true
	}
	stderr := string(exitErr.Stderr)
	for _, p := range unsupportedArgPatterns {
		if strings.Contains(stderr, p) {
			return true
		}
	}
	return false
}

// LookPath 检查二进制是否在 PATH 中，返回绝对路径或错误。
func LookPath(command string) (string, error) {
	return exec.LookPath(command)
}

// 全局缓存：避免同一进程内对同一命令行反复执行 HealthCheck。
var (
	cacheMu     sync.RWMutex
	resultCache = map[string]error{}
)

// CheckCached 带缓存的健康检测。同一 command+specs 组合仅执行一次。
func CheckCached(command string, specs []semtypes.HealthCheckSpec) error {
	cacheMu.RLock()
	key := cacheKey(command, specs)
	if err, ok := resultCache[key]; ok {
		cacheMu.RUnlock()
		return err
	}
	cacheMu.RUnlock()

	err := Check(command, specs)

	cacheMu.Lock()
	resultCache[key] = err
	cacheMu.Unlock()
	return err
}

func cacheKey(command string, specs []semtypes.HealthCheckSpec) string {
	var sb strings.Builder
	sb.WriteString(command)
	sb.WriteByte('|')
	for _, s := range specs {
		args, expectOutput, unexpectedOutput := getCMDSpecs(s)
		sb.WriteString(strings.Join(args, " "))
		sb.WriteByte('=')
		sb.WriteString(expectOutput)
		sb.WriteByte(',')
		sb.WriteString(unexpectedOutput)
		sb.WriteByte(';')
	}
	return sb.String()
}

// CleanupCache 清除缓存（主要用于测试 teardown）。
func CleanupCache() {
	cacheMu.Lock()
	resultCache = map[string]error{}
	cacheMu.Unlock()
}
