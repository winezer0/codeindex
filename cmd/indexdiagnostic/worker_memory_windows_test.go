//go:build windows

package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const workerJobMemoryHelperEnvironment = "CODEINDEX_DIAGNOSTIC_JOB_TEST_HELPER"

// TestReadWorkerJobMemoryQueriesAssignedJob checks the worker's immediate Job without a memory load.
func TestReadWorkerJobMemoryQueriesAssignedJob(t *testing.T) {
	for _, limit := range []uint64{0, 1 << 30} {
		name := "unlimited"
		if limit != 0 {
			name = "commit_limit"
		}
		t.Run(name, func(t *testing.T) {
			testAssignedWorkerJobMemory(t, limit)
		})
	}
}

// testAssignedWorkerJobMemory holds the child at a handshake until its Job has been assigned.
func testAssignedWorkerJobMemory(t *testing.T, limit uint64) {
	t.Helper()
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := windows.CloseHandle(job); err != nil {
			t.Errorf("close test Job: %v", err)
		}
	})
	var information windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	if limit != 0 {
		information.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_JOB_MEMORY
		information.JobMemoryLimit = uintptr(limit)
	}
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&information)), uint32(unsafe.Sizeof(information))); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	command := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestWorkerJobMemoryHelper$", "-test.timeout=10s")
	command.Env = workerJobMemoryHelperEnvironmentValues()
	command.Stderr = os.Stderr
	input, err := command.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := input.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
			t.Logf("close helper input: %v", err)
		}
		if command.ProcessState != nil {
			return
		}
		if err := command.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
			t.Logf("stop helper: %v", err)
		}
		if err := command.Wait(); err != nil {
			t.Logf("wait for stopped helper: %v", err)
		}
	})
	process, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE,
		false, uint32(command.Process.Pid))
	if err != nil {
		t.Fatal(err)
	}
	assignErr := windows.AssignProcessToJobObject(job, process)
	closeErr := windows.CloseHandle(process)
	if err := errors.Join(assignErr, closeErr); err != nil {
		t.Fatal(err)
	}
	if _, err := input.Write([]byte{1}); err != nil {
		t.Fatal(err)
	}
	var sample workerJobMemory
	if err := json.NewDecoder(output).Decode(&sample); err != nil {
		t.Fatal(err)
	}
	if !sample.Available || sample.Error != "" {
		t.Fatalf("assigned worker Job is unavailable: %+v", sample)
	}
	if sample.JobCommitLimitBytes != limit || sample.PeakJobCommitBytes == 0 {
		t.Fatalf("worker Job sample = %+v, want limit %d and a nonzero peak", sample, limit)
	}
	assertWorkerJobObservationTime(t, sample.ObservedAtUTC)
	if err := windows.QueryInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&information)), uint32(unsafe.Sizeof(information)), nil); err != nil {
		t.Fatal(err)
	}
	if uint64(information.PeakJobMemoryUsed) < sample.PeakJobCommitBytes {
		t.Fatalf("parent peak %d is below the earlier child observation %d",
			information.PeakJobMemoryUsed, sample.PeakJobCommitBytes)
	}
	if _, err := input.Write([]byte{2}); err != nil {
		t.Fatal(err)
	}
	if err := command.Wait(); err != nil {
		t.Fatal(err)
	}
}

// workerJobMemoryHelperEnvironmentValues replaces the helper marker without duplicate environment keys.
func workerJobMemoryHelperEnvironmentValues() []string {
	values := make([]string, 0, len(os.Environ())+1)
	for _, value := range os.Environ() {
		if !strings.HasPrefix(value, workerJobMemoryHelperEnvironment+"=") {
			values = append(values, value)
		}
	}
	return append(values, workerJobMemoryHelperEnvironment+"=1")
}

// TestWorkerJobMemoryHelper waits for assignment and stays alive until the parent queries the Job.
func TestWorkerJobMemoryHelper(t *testing.T) {
	if os.Getenv(workerJobMemoryHelperEnvironment) != "1" {
		return
	}
	var signal [1]byte
	if _, err := io.ReadFull(os.Stdin, signal[:]); err != nil {
		t.Fatal(err)
	}
	if err := json.NewEncoder(os.Stdout).Encode(readWorkerJobMemory()); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadFull(os.Stdin, signal[:]); err != nil {
		t.Fatal(err)
	}
}

// TestReadWorkerJobMemoryAvailability never treats unavailable host Job data as measured zero bytes.
func TestReadWorkerJobMemoryAvailability(t *testing.T) {
	sample := readWorkerJobMemory()
	assertWorkerJobObservationTime(t, sample.ObservedAtUTC)
	if sample.Available {
		if sample.Error != "" || sample.PeakJobCommitBytes == 0 {
			t.Fatalf("invalid available Job memory observation: %+v", sample)
		}
		return
	}
	if !strings.HasPrefix(sample.Error, "query current worker Job memory: ") ||
		sample.PeakJobCommitBytes != 0 || sample.JobCommitLimitBytes != 0 {
		t.Fatalf("invalid unavailable Job memory observation: %+v", sample)
	}
}

// assertWorkerJobObservationTime checks the timestamp represents a valid UTC observation time.
func assertWorkerJobObservationTime(t *testing.T, value string) {
	t.Helper()
	if _, err := time.Parse(time.RFC3339Nano, value); err != nil || !strings.HasSuffix(value, "Z") {
		t.Fatalf("invalid UTC Job observation time %q: %v", value, err)
	}
}
