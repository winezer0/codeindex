//go:build windows

package indexprep

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	workerHelperModeEnv       = "CODEINDEX_INDEXPREP_TEST_WORKER_MODE"
	workerHelperPIDEnv        = "CODEINDEX_INDEXPREP_TEST_WORKER_PID_FILE"
	workerHelperCPUWorkersEnv = "CODEINDEX_INDEXPREP_TEST_WORKER_CPU_WORKERS"
)

var workerCPUChecksum uint64

func TestConfigureWorkerJobAppliesCommitAndCPULimits(t *testing.T) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(job)
	options := WorkerOptions{Enabled: true, CPUPercent: 25, MemoryCommitLimitBytes: 3 << 30}
	if err := configureWorkerJob(job, options); err != nil {
		t.Fatal(err)
	}
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	if err := windows.QueryInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits)), nil); err != nil {
		t.Fatal(err)
	}
	wantFlags := uint32(windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE | windows.JOB_OBJECT_LIMIT_JOB_MEMORY)
	if limits.BasicLimitInformation.LimitFlags&wantFlags != wantFlags || uint64(limits.JobMemoryLimit) != options.MemoryCommitLimitBytes {
		t.Fatalf("job commit limits flags=%#x limit=%d", limits.BasicLimitInformation.LimitFlags, limits.JobMemoryLimit)
	}
	var cpu jobCPURateControl
	if err := windows.QueryInformationJobObject(job, jobObjectCPURateControlInformation,
		uintptr(unsafe.Pointer(&cpu)), uint32(unsafe.Sizeof(cpu)), nil); err != nil {
		t.Fatal(err)
	}
	wantCPUFlags := uint32(jobCPURateControlEnable | jobCPURateControlHardCap)
	if cpu.ControlFlags != wantCPUFlags || cpu.CPURate != 2500 {
		t.Fatalf("job CPU cap = %+v, want flags %#x rate 2500", cpu, wantCPUFlags)
	}
}

func TestWorkerProcessCancellationKillsChildProcesses(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "worker-child.pid")
	t.Setenv(workerHelperModeEnv, "parent")
	t.Setenv(workerHelperPIDEnv, pidFile)
	handle, err := startWorkerProcess(os.Args[0], []string{"-test.run=^TestWorkerProcessHelper$"}, WorkerOptions{Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	defer handle.close()
	var childPID int
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if bytes, readErr := os.ReadFile(pidFile); readErr == nil {
			childPID, err = strconv.Atoi(string(bytes))
			if err != nil {
				t.Fatal(err)
			}
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if childPID == 0 {
		t.Fatal("worker did not create its child process")
	}
	child, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(childPID))
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(child)
	handle.terminate()
	_ = handle.wait()
	result, err := windows.WaitForSingleObject(child, 5_000)
	if err != nil {
		t.Fatal(err)
	}
	if result != windows.WAIT_OBJECT_0 {
		t.Fatalf("descendant wait result = %d, want terminated process", result)
	}
}

// TestWorkerProcessHelper runs isolated descendants used by worker resource tests.
func TestWorkerProcessHelper(t *testing.T) {
	switch os.Getenv(workerHelperModeEnv) {
	case "parent":
		command := exec.Command(os.Args[0], "-test.run=^TestWorkerProcessHelper$")
		command.Env = make([]string, 0, len(os.Environ())+1)
		for _, entry := range os.Environ() {
			if !strings.HasPrefix(entry, workerHelperModeEnv+"=") {
				command.Env = append(command.Env, entry)
			}
		}
		command.Env = append(command.Env, workerHelperModeEnv+"=child")
		command.Stdin, command.Stdout, command.Stderr = os.Stdin, io.Discard, io.Discard
		if err := command.Start(); err != nil {
			t.Fatal(err)
		}
		pidFile := os.Getenv(workerHelperPIDEnv)
		stagedPIDFile := pidFile + ".tmp"
		if err := os.WriteFile(stagedPIDFile, []byte(strconv.Itoa(command.Process.Pid)), 0o600); err != nil {
			t.Fatal(err)
		}
		// Publish the PID only after its complete contents are available to the parent.
		if err := os.Rename(stagedPIDFile, pidFile); err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, os.Stdin)
	case "child":
		_, _ = io.Copy(io.Discard, os.Stdin)
	case "cpu-burn":
		// Wait until the parent has assigned this process to its Job Object.
		_, _ = io.Copy(io.Discard, os.Stdin)
		workers, _ := strconv.Atoi(os.Getenv(workerHelperCPUWorkersEnv))
		if workers < 1 {
			workers = 1
		}
		runtime.GOMAXPROCS(workers)
		stop := make(chan struct{})
		var group sync.WaitGroup
		for i := 0; i < workers; i++ {
			group.Add(1)
			go func() {
				defer group.Done()
				var iterations uint64
				for {
					select {
					case <-stop:
						atomic.AddUint64(&workerCPUChecksum, iterations)
						return
					default:
						iterations++
					}
				}
			}()
		}
		time.Sleep(1500 * time.Millisecond)
		close(stop)
		group.Wait()
	case "allocate":
		// Wait until the parent has assigned this process to its Job Object.
		_, _ = io.Copy(io.Discard, os.Stdin)
		memory := make([]byte, 256<<20)
		for offset := 0; offset < len(memory); offset += os.Getpagesize() {
			memory[offset] = 1
		}
	}
}

func TestWorkerJobEnforcesCommittedMemoryLimit(t *testing.T) {
	t.Setenv(workerHelperModeEnv, "allocate")
	options := WorkerOptions{Enabled: true, MemoryCommitLimitBytes: 64 << 20}
	handle, err := startWorkerProcess(os.Args[0], []string{"-test.run=^TestWorkerProcessHelper$"}, options)
	if err != nil {
		t.Fatal(err)
	}
	defer handle.close()
	if err := handle.stdin.Close(); err != nil {
		t.Fatal(err)
	}
	handle.stdin = nil
	if err := handle.wait(); err == nil {
		t.Fatal("worker completed despite touching 256 MiB under a 64 MiB Job Object commit limit")
	}
	if !handle.hitMemoryLimit(options) {
		t.Fatalf("worker was terminated without memory-limit classification: exit=%v peak_job_commit=%d", handle.command.ProcessState, handle.peakCommitBytes())
	}
}

func TestWorkerJobEnforcesCPUHardLimit(t *testing.T) {
	workers := min(runtime.NumCPU(), 8)
	if workers < 1 {
		workers = 1
	}
	t.Setenv(workerHelperModeEnv, "cpu-burn")
	t.Setenv(workerHelperCPUWorkersEnv, strconv.Itoa(workers))

	baseline := measureWorkerCPU(t, WorkerOptions{Enabled: true})
	capped := measureWorkerCPU(t, WorkerOptions{Enabled: true, CPUPercent: 1})
	t.Logf("worker CPU time: unlimited=%s, 1%% Job Object hard cap=%s across %d CPU workers", baseline, capped, workers)
	if baseline < 500*time.Millisecond {
		t.Fatalf("unlimited worker did not produce a sustained CPU load: %s", baseline)
	}
	if capped >= baseline*3/4 {
		t.Fatalf("1%% Job Object CPU cap did not reduce worker CPU time: unlimited=%s capped=%s", baseline, capped)
	}
}

func measureWorkerCPU(t *testing.T, options WorkerOptions) time.Duration {
	t.Helper()
	handle, err := startWorkerProcess(os.Args[0], []string{"-test.run=^TestWorkerProcessHelper$"}, options)
	if err != nil {
		t.Fatal(err)
	}
	defer handle.close()
	if err := handle.stdin.Close(); err != nil {
		t.Fatal(err)
	}
	handle.stdin = nil
	if err := handle.wait(); err != nil {
		t.Fatalf("CPU worker failed: %v", err)
	}
	state := handle.command.ProcessState
	if state == nil {
		t.Fatal("CPU worker exited without process state")
	}
	return state.UserTime() + state.SystemTime()
}
