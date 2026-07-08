//go:build !windows

// 构建约束：仅在非Windows系统(Unix/Linux/macOS)编译本文件

// Package platform 隔离Gortex运行时少量操作系统特定底层能力
// 包含：优雅退出捕获信号、进程存活检测与终止、子进程脱离终端会话的进程属性配置
// 将所有系统差异收拢在本包，其余业务代码无需区分操作系统，可跨平台无改动编译
package platform

import (
	"os"
	"syscall"
)

// ShutdownSignals 返回常驻进程需要捕获的优雅退出信号列表
// Unix 系统下为 SIGINT(控制台Ctrl+C)、SIGTERM(kill默认信号/托管程序停止指令)
func ShutdownSignals() []os.Signal {
	return []os.Signal{syscall.SIGINT, syscall.SIGTERM}
}

// ProcessAlive 检测指定PID的进程当前是否存在
// Unix 标准探测方式：向进程发送信号0，仅执行权限校验、不实际发送信号；
// 调用无错误则代表进程存在且当前进程有权限访问该PID
func ProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	return syscall.Kill(pid, 0) == nil
}

// TerminateProcess 向进程发送优雅终止信号 SIGTERM，允许进程执行收尾逻辑后退出
func TerminateProcess(pid int) error {
	if pid <= 0 {
		return nil
	}
	return syscall.Kill(pid, syscall.SIGTERM)
}

// KillProcess 强制杀死进程，发送不可捕获、不可忽略的 SIGKILL 信号，无机会执行清理逻辑
func KillProcess(pid int) error {
	if pid <= 0 {
		return nil
	}
	return syscall.Kill(pid, syscall.SIGKILL)
}

// DetachSysProcAttr 返回进程属性配置，用于让新建子进程脱离父进程控制终端
// Setsid=true 将子进程创建独立会话，父终端按下Ctrl+C时信号不会转发给后台守护进程
func DetachSysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setsid: true}
}
