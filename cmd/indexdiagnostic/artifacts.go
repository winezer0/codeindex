package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime/pprof"
	"sync"
	"time"

	"github.com/winezer0/codeindex/indexprogress"
)

const (
	diagnosticProgressOutput  = "EVENT %s#%d %s %d/%d %s elapsed=%s\n"
	diagnosticCreateHeapError = "diagnostic: create heap profile: %w"
	diagnosticWriteHeapError  = "diagnostic: write heap profile: %w"
)

type eventRecord struct {
	Phase, Operation string
	Execution        int
	State            indexprogress.State
	Completed, Total int
	Unit             string
	Workers          int
	ElapsedMS        int64
	At               string
}

// diagnosticArtifacts owns profiles and a serialized, bounded first evidence error.
type diagnosticArtifacts struct {
	mu          sync.Mutex
	cpu, events io.WriteCloser
	cpuActive   bool
	encoder     *json.Encoder
	stderr      io.Writer
	eventErr    error
}

// startDiagnosticArtifacts never starts parent CPU sampling when execution is isolated.
func startDiagnosticArtifacts(paths diagnosticPaths, isolated bool, stderr io.Writer) (*diagnosticArtifacts, error) {
	artifacts := &diagnosticArtifacts{stderr: stderr}
	cpu, err := os.Create(paths.cpu)
	if err != nil {
		return nil, err
	}
	artifacts.cpu = cpu
	if !isolated {
		if err = pprof.StartCPUProfile(artifacts.cpu); err != nil {
			return nil, errors.Join(err, artifacts.Close())
		}
		artifacts.cpuActive = true
	}
	events, err := os.Create(paths.events)
	if err != nil {
		return nil, errors.Join(err, artifacts.Close())
	}
	artifacts.events = events
	artifacts.encoder = json.NewEncoder(artifacts.events)
	return artifacts, nil
}

// record preserves every progress record while retaining the first write error without unbounded accumulation.
func (artifacts *diagnosticArtifacts) record(event indexprogress.Event) {
	artifacts.mu.Lock()
	defer artifacts.mu.Unlock()
	record := eventRecord{Phase: event.Phase, Operation: event.Operation, Execution: event.Execution, State: event.State,
		Completed: event.Completed, Total: event.Total, Unit: event.Unit, Workers: event.Workers, ElapsedMS: event.Elapsed.Milliseconds(), At: time.Now().Format(time.RFC3339Nano)}
	encodeErr := artifacts.encoder.Encode(record)
	_, logErr := fmt.Fprintf(artifacts.stderr, diagnosticProgressOutput, event.Operation, event.Execution, event.State, event.Completed, event.Total, event.Unit, event.Elapsed.Round(time.Second))
	if artifacts.eventErr == nil {
		artifacts.eventErr = errors.Join(encodeErr, logErr)
	}
}

// Close flushes profiles and closes each output once; the deferred second call is safe.
func (artifacts *diagnosticArtifacts) Close() error {
	artifacts.mu.Lock()
	defer artifacts.mu.Unlock()
	if artifacts.cpuActive {
		pprof.StopCPUProfile()
		artifacts.cpuActive = false
	}
	err := artifacts.eventErr
	artifacts.eventErr = nil
	if artifacts.cpu != nil {
		err = errors.Join(err, artifacts.cpu.Close())
		artifacts.cpu = nil
	}
	if artifacts.events != nil {
		err = errors.Join(err, artifacts.events.Close())
		artifacts.events = nil
	}
	return err
}

// writeDiagnosticHeap reports creation, encoding and close failures as failed evidence capture.
func writeDiagnosticHeap(path string) error {
	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf(diagnosticCreateHeapError, err)
	}
	if err = errors.Join(pprof.WriteHeapProfile(file), file.Close()); err != nil {
		return fmt.Errorf(diagnosticWriteHeapError, err)
	}
	return nil
}
