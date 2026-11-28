//go:build !windows

package main

import "time"

// readWorkerJobMemory explicitly distinguishes unsupported counters from a measured zero.
func readWorkerJobMemory() workerJobMemory {
	return workerJobMemory{ObservedAtUTC: time.Now().UTC().Format(time.RFC3339Nano),
		Error: "worker Job memory counters are unavailable on this platform"}
}
