//go:build windows

package main

import (
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// readWorkerJobMemory queries the immediate Job of the actual worker, including descendants.
func readWorkerJobMemory() workerJobMemory {
	var information windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	err := windows.QueryInformationJobObject(0, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&information)), uint32(unsafe.Sizeof(information)), nil)
	result := workerJobMemory{ObservedAtUTC: time.Now().UTC().Format(time.RFC3339Nano)}
	if err != nil {
		result.Error = "query current worker Job memory: " + err.Error()
		return result
	}
	result.Available = true
	result.PeakJobCommitBytes = uint64(information.PeakJobMemoryUsed)
	if information.BasicLimitInformation.LimitFlags&windows.JOB_OBJECT_LIMIT_JOB_MEMORY != 0 {
		result.JobCommitLimitBytes = uint64(information.JobMemoryLimit)
	}
	return result
}
