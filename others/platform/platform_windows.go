//go:build windows

package platform

import (
	"os"
	"syscall"

	"golang.org/x/sys/windows"
)

// stillActive Windows 常量，对应 Win32 API GetExitCodeProcess 返回值
// 进程仍在运行时会返回 259，即 STILL_ACTIVE / STATUS_PENDING
const stillActive = 259

// ShutdownSignals 返回常驻进程需要捕获的优雅退出信号
// Windows 不存在 SIGTERM 信号；仅 os.Interrupt 可捕获 Ctrl+C / Ctrl-Break，是跨平台唯一可用中断信号
func ShutdownSignals() []os.Signal {
	return []os.Signal{os.Interrupt}
}

// ProcessAlive 判断指定 PID 进程是否存在且仍在运行
// 实现逻辑：打开进程查询句柄，读取进程退出码；只有运行中进程才会返回 stillActive(259)
func ProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h) //nolint:errcheck // best-effort handle close
	var code uint32
	if err := windows.GetExitCodeProcess(h, &code); err != nil {
		return false
	}
	return code == stillActive
}

// TerminateProcess 请求进程退出
// Windows 无控制台后台进程可接收的优雅信号，该方法底层等同于强制杀死进程 KillProcess
// 守护进程标准停止方案优先走控制套接字 RPC；此方法仅作为套接字无响应时的兜底方案
func TerminateProcess(pid int) error {
	return KillProcess(pid)
}

// KillProcess forcibly terminates the process.
func KillProcess(pid int) error {
	if pid <= 0 {
		return nil
	}
	p, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return p.Kill()
}

// DetachSysProcAttr 返回Windows专用进程创建属性，实现子进程完全脱离父控制台
// CREATE_NEW_PROCESS_GROUP：新建独立进程组，父控制台Ctrl+C不会转发给子进程
// DETACHED_PROCESS：子进程不继承父控制台，后台独立运行无弹窗黑窗口
func DetachSysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{
		CreationFlags: windows.CREATE_NEW_PROCESS_GROUP | windows.DETACHED_PROCESS,
	}
}
