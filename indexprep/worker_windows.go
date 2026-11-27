//go:build windows

package indexprep

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	jobObjectCPURateControlInformation = 15
	jobCPURateControlEnable            = 0x1
	jobCPURateControlHardCap           = 0x4
	statusCommitmentLimit              = uint32(0xC000012D)
)

type jobCPURateControl struct {
	ControlFlags uint32
	CPURate      uint32
}

type workerHandle struct {
	command   *exec.Cmd
	stdin     workerWriteCloser
	stdout    workerReadCloser
	job       windows.Handle
	waitMu    sync.Mutex
	waited    bool
	waitError error
}

func startWorkerProcess(executable string, arguments []string, options WorkerOptions) (*workerHandle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, err
	}
	closeJob := true
	defer func() {
		if closeJob {
			_ = windows.CloseHandle(job)
		}
	}()
	if err := configureWorkerJob(job, options); err != nil {
		return nil, err
	}
	command := exec.Command(executable, arguments...)
	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	command.Stderr = os.Stderr
	stdin, err := command.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := command.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return nil, err
	}
	if err := command.Start(); err != nil {
		_ = stdin.Close()
		_ = stdout.Close()
		return nil, err
	}
	process, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(command.Process.Pid))
	if err != nil {
		_ = command.Process.Kill()
		_ = command.Wait()
		_ = stdin.Close()
		_ = stdout.Close()
		return nil, fmt.Errorf("indexprep: open worker process for job assignment: %w", err)
	}
	assignErr := windows.AssignProcessToJobObject(job, process)
	_ = windows.CloseHandle(process)
	if assignErr != nil {
		_ = command.Process.Kill()
		_ = command.Wait()
		_ = stdin.Close()
		_ = stdout.Close()
		return nil, fmt.Errorf("indexprep: assign worker to resource job: %w", assignErr)
	}
	closeJob = false
	return &workerHandle{command: command, stdin: stdin, stdout: stdout, job: job}, nil
}

func configureWorkerJob(job windows.Handle, options WorkerOptions) error {
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if options.MemoryCommitLimitBytes > 0 {
		if options.MemoryCommitLimitBytes > uint64(^uintptr(0)) {
			return errors.New("indexprep: committed-memory limit exceeds the platform address size")
		}
		limits.BasicLimitInformation.LimitFlags |= windows.JOB_OBJECT_LIMIT_JOB_MEMORY
		limits.JobMemoryLimit = uintptr(options.MemoryCommitLimitBytes)
	}
	_, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits)))
	if err != nil {
		return fmt.Errorf("indexprep: configure worker commit-memory job limit: %w", err)
	}
	if options.CPUPercent > 0 {
		cpu := jobCPURateControl{ControlFlags: jobCPURateControlEnable | jobCPURateControlHardCap, CPURate: options.CPUPercent * 100}
		_, err = windows.SetInformationJobObject(job, jobObjectCPURateControlInformation,
			uintptr(unsafe.Pointer(&cpu)), uint32(unsafe.Sizeof(cpu)))
		if err != nil {
			return fmt.Errorf("indexprep: configure worker CPU hard cap: %w", err)
		}
	}
	return nil
}

func (handle *workerHandle) wait() error {
	handle.waitMu.Lock()
	defer handle.waitMu.Unlock()
	if handle.waited {
		return handle.waitError
	}
	handle.waitError = handle.command.Wait()
	handle.waited = true
	return handle.waitError
}

func (handle *workerHandle) terminate() {
	if handle == nil {
		return
	}
	if handle.job != 0 {
		_ = windows.TerminateJobObject(handle.job, 1)
		return
	}
	if handle.command != nil && handle.command.Process != nil {
		_ = handle.command.Process.Kill()
	}
}

func (handle *workerHandle) hitMemoryLimit(options WorkerOptions) bool {
	if options.MemoryCommitLimitBytes == 0 {
		return false
	}
	if handle.command.ProcessState != nil && uint32(handle.command.ProcessState.ExitCode()) == statusCommitmentLimit {
		return true
	}
	return handle.peakCommitBytes() >= options.MemoryCommitLimitBytes
}

func (handle *workerHandle) peakCommitBytes() uint64 {
	if handle == nil || handle.job == 0 {
		return 0
	}
	var information windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	err := windows.QueryInformationJobObject(handle.job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&information)), uint32(unsafe.Sizeof(information)), nil)
	if err != nil {
		return 0
	}
	return uint64(information.PeakJobMemoryUsed)
}

func (handle *workerHandle) closePipes() error {
	var errorsFound []error
	if handle.stdin != nil {
		if err := handle.stdin.Close(); err != nil {
			if !errors.Is(err, os.ErrClosed) {
				errorsFound = append(errorsFound, err)
			}
		}
		handle.stdin = nil
	}
	if handle.stdout != nil {
		if err := handle.stdout.Close(); err != nil {
			if !errors.Is(err, os.ErrClosed) {
				errorsFound = append(errorsFound, err)
			}
		}
		handle.stdout = nil
	}
	return errors.Join(errorsFound...)
}

func (handle *workerHandle) close() {
	if handle == nil {
		return
	}
	if !handle.waited {
		handle.terminate()
		_ = handle.wait()
	}
	_ = handle.closePipes()
	if handle.job != 0 {
		_ = windows.CloseHandle(handle.job)
		handle.job = 0
	}
}
