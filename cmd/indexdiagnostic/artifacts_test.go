package main

import (
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/indexprogress"
)

type diagnosticFaultWriter struct {
	writeError, closeError error
	writes, closes         int
}

func (writer *diagnosticFaultWriter) Write(data []byte) (int, error) {
	writer.writes++
	if writer.writeError != nil {
		return 0, writer.writeError
	}
	return len(data), nil
}

func (writer *diagnosticFaultWriter) Close() error {
	writer.closes++
	return writer.closeError
}

// TestDiagnosticArtifactOwnership verifies concurrent callbacks and single-owner cleanup preserve evidence failures.
func TestDiagnosticArtifactOwnership(t *testing.T) {
	writeFailure := errors.New("event destination failed")
	logFailure := errors.New("progress destination failed")
	closeFailure := errors.New("profile close failed")
	events := &diagnosticFaultWriter{writeError: writeFailure}
	stderr := &diagnosticFaultWriter{writeError: logFailure}
	cpu := &diagnosticFaultWriter{closeError: closeFailure}
	artifacts := &diagnosticArtifacts{events: events, cpu: cpu, encoder: json.NewEncoder(events), stderr: stderr}
	var callbacks sync.WaitGroup
	for range 8 {
		callbacks.Add(1)
		go func() { defer callbacks.Done(); artifacts.record(indexprogress.Event{}) }()
	}
	callbacks.Wait()
	err := artifacts.Close()
	require.ErrorIs(t, err, writeFailure)
	require.ErrorIs(t, err, logFailure)
	require.ErrorIs(t, err, closeFailure)
	require.NoError(t, artifacts.Close())
	require.Equal(t, 1, cpu.closes)
	require.Equal(t, 1, events.closes)
	require.Equal(t, 8, stderr.writes)
}

// TestDiagnosticArtifactStartupFailure releases profiling ownership after a later output creation fails.
func TestDiagnosticArtifactStartupFailure(t *testing.T) {
	root := t.TempDir()
	paths := diagnosticPaths{cpu: root, events: filepath.Join(root, "events.jsonl")}
	_, err := startDiagnosticArtifacts(paths, false, io.Discard)
	require.Error(t, err)
	paths.cpu = filepath.Join(root, "cpu.pprof")
	paths.events = root
	_, err = startDiagnosticArtifacts(paths, false, io.Discard)
	require.Error(t, err)
	paths.events = filepath.Join(root, "events.jsonl")
	artifacts, err := startDiagnosticArtifacts(paths, false, io.Discard)
	require.NoError(t, err)
	artifacts.record(indexprogress.Event{})
	require.NoError(t, artifacts.Close())
	require.NoError(t, writeDiagnosticHeap(filepath.Join(root, "heap.pprof")))
	require.ErrorContains(t, writeDiagnosticHeap(root), "create heap profile")
}
