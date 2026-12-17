package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/winezer0/codeindex/indexprep"
	"github.com/winezer0/codeindex/indexprogress"
)

func newTestWorkerObserver(t *testing.T) (*workerMemoryObserver, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	output, samples := &bytes.Buffer{}, &bytes.Buffer{}
	observer := &workerMemoryObserver{destination: output, encoder: json.NewEncoder(samples),
		started: time.Now(), directory: t.TempDir(), boundaries: make(map[string]bool), jobReady: true,
		queryJob: func() workerJobMemory {
			return workerJobMemory{Available: true, ObservedAtUTC: time.Now().UTC().Format(time.RFC3339Nano), PeakJobCommitBytes: 100}
		},
		readMemory: func(mem *runtime.MemStats) { mem.HeapAlloc, mem.NumGC, mem.NumForcedGC = 321, 4, 7 },
		writeHeap:  func(writer io.Writer) error { _, err := io.WriteString(writer, "test heap"); return err }}
	return observer, output, samples
}

func workerProgressFrame(t *testing.T, event indexprogress.Event) []byte {
	t.Helper()
	var payload bytes.Buffer
	frame := struct {
		Type              string               `json:"type"`
		Progress          *indexprogress.Event `json:"progress"`
		ProgressElapsedMS int64                `json:"progress_elapsed_ms"`
	}{Type: "progress", Progress: &event, ProgressElapsedMS: 1234}
	if err := json.NewEncoder(&payload).Encode(frame); err != nil {
		t.Fatal(err)
	}
	return payload.Bytes()
}

func readWorkerSamples(t *testing.T, payload []byte) []workerMemorySample {
	t.Helper()
	decoder := json.NewDecoder(bytes.NewReader(payload))
	var samples []workerMemorySample
	for {
		var sample workerMemorySample
		if err := decoder.Decode(&sample); errors.Is(err, io.EOF) {
			return samples
		} else if err != nil {
			t.Fatal(err)
		}
		samples = append(samples, sample)
	}
}

// TestWorkerMemoryObserverDiagnosticCompaction samples both sides without rewriting output.
func TestWorkerMemoryObserverDiagnosticCompaction(t *testing.T) {
	observer, output, samples := newTestWorkerObserver(t)
	var expected bytes.Buffer
	for _, state := range []indexprogress.State{indexprogress.StateStarted, indexprogress.StateCompleted} {
		frame := workerProgressFrame(t, indexprogress.Event{Operation: indexprogress.OperationCompactDiagnostics, Execution: 1, State: state})
		expected.Write(frame)
		if _, err := observer.Write(frame); err != nil {
			t.Fatal(err)
		}
	}
	got := readWorkerSamples(t, samples.Bytes())
	if !bytes.Equal(output.Bytes(), expected.Bytes()) || len(got) != 2 || observer.sampleError != nil {
		t.Fatalf("compaction samples=%d error=%v", len(got), observer.sampleError)
	}
	if got[0].HeapProfilePath != "" || got[1].HeapProfilePath == "" {
		t.Fatal("expected start memory counters and completed heap profile")
	}
}

// TestWorkerMemoryObserverRepeatedResolverPasses captures distinct consumer lifetimes.
func TestWorkerMemoryObserverRepeatedResolverPasses(t *testing.T) {
	observer, output, samples := newTestWorkerObserver(t)
	var expected bytes.Buffer
	for execution := 1; execution <= 2; execution++ {
		frame := workerProgressFrame(t, indexprogress.Event{Operation: indexprogress.OperationResolvePendingDataflow, Execution: execution, State: indexprogress.StateCompleted})
		expected.Write(frame)
		if _, err := observer.Write(frame); err != nil {
			t.Fatal(err)
		}
	}
	got := readWorkerSamples(t, samples.Bytes())
	if observer.sampleError != nil || !bytes.Equal(output.Bytes(), expected.Bytes()) || len(got) != 2 {
		t.Fatalf("pass sampling changed worker output: samples=%d error=%v", len(got), observer.sampleError)
	}
	for index, sample := range got {
		if sample.Execution != index+1 || sample.HeapProfilePath == "" || sample.MemStats.NumForcedGC != 7 {
			t.Fatalf("missing natural-heap pass boundary: %+v", sample)
		}
	}
}

func TestWorkerMemoryObserverPreservesLargeAndFragmentedFrames(t *testing.T) {
	progress := workerProgressFrame(t, indexprogress.Event{Operation: indexprogress.OperationParseFiles, Execution: 1, State: indexprogress.StateCompleted})
	payload := append([]byte("{\"type\":\"result\",\"result\":{\"data\":\""+strings.Repeat("x", 1<<20)+"\"}}\n"), progress...)
	for _, chunk := range []int{1, 7, 511, len(payload)} {
		t.Run(fmt.Sprint(chunk), func(t *testing.T) {
			observer, output, samples := newTestWorkerObserver(t)
			for offset := 0; offset < len(payload); offset += chunk {
				part := payload[offset:min(offset+chunk, len(payload))]
				if count, err := observer.Write(part); err != nil || count != len(part) {
					t.Fatalf("write=(%d,%v), want %d", count, err, len(part))
				}
			}
			if !bytes.Equal(output.Bytes(), payload) || observer.sampleError != nil {
				t.Fatalf("protocol changed or observation failed: %v", observer.sampleError)
			}
			if cap(observer.pending) > 2*workerMemoryProgressLimit {
				t.Fatalf("unexpected frame retention: %d bytes", cap(observer.pending))
			}
			got := readWorkerSamples(t, samples.Bytes())
			if len(got) != 1 || got[0].OperationElapsedMS != 1234 || got[0].MemStats.HeapAlloc != 321 {
				t.Fatalf("unexpected progress samples: %+v", got)
			}
		})
	}
}

func TestWorkerMemoryObserverSamplesEachBoundaryOnce(t *testing.T) {
	observer, _, samples := newTestWorkerObserver(t)
	event := indexprogress.Event{Operation: indexprogress.OperationParseFiles, Execution: 1}
	for _, state := range []indexprogress.State{indexprogress.StateStarted, indexprogress.StateRunning, indexprogress.StateRunning, indexprogress.StateCompleted, indexprogress.StateCompleted} {
		event.State = state
		if _, err := observer.Write(workerProgressFrame(t, event)); err != nil {
			t.Fatal(err)
		}
	}
	got := readWorkerSamples(t, samples.Bytes())
	if len(got) != 2 || got[0].State != indexprogress.StateStarted || got[1].State != indexprogress.StateCompleted {
		t.Fatalf("unexpected boundaries: %+v", got)
	}
	if got[0].MemStats.NumForcedGC != 7 || got[1].GCsSincePreviousMemorySample != 0 {
		t.Fatal("natural GC state was not retained")
	}
	if _, err := time.Parse(time.RFC3339Nano, got[1].MemStatsObservedAtUTC); err != nil {
		t.Fatal(err)
	}
}

func TestWorkerMemoryObserverRecoversAfterOversizedProgress(t *testing.T) {
	observer, output, samples := newTestWorkerObserver(t)
	payload := []byte("{\"type\":\"progress\",\"padding\":\"" + strings.Repeat("x", workerMemoryProgressLimit) + "\"}\n")
	payload = append(payload, workerProgressFrame(t, indexprogress.Event{Operation: indexprogress.OperationParseFiles, Execution: 1, State: indexprogress.StateFailed})...)
	if _, err := observer.Write(payload); err != nil {
		t.Fatal(err)
	}
	if observer.sampleError == nil || !bytes.Equal(output.Bytes(), payload) || len(readWorkerSamples(t, samples.Bytes())) != 1 {
		t.Fatal("oversized observation did not remain bounded and recover without changing stdout")
	}
}

func TestWorkerMemoryObserverConcurrentFrames(t *testing.T) {
	observer, output, samples := newTestWorkerObserver(t)
	var wait sync.WaitGroup
	for execution := 1; execution <= 8; execution++ {
		frame := workerProgressFrame(t, indexprogress.Event{Operation: indexprogress.OperationParseFiles, Execution: execution, State: indexprogress.StateCompleted})
		wait.Add(1)
		go func() { defer wait.Done(); _, _ = observer.Write(frame) }()
	}
	wait.Wait()
	decoder := json.NewDecoder(bytes.NewReader(output.Bytes()))
	for count := 0; count < 8; count++ {
		var frame any
		if err := decoder.Decode(&frame); err != nil {
			t.Fatalf("concurrent frame interleaving: %v", err)
		}
	}
	if observer.sampleError != nil || len(readWorkerSamples(t, samples.Bytes())) != 8 {
		t.Fatalf("missing samples: %v", observer.sampleError)
	}
}

type workerShortWriter struct{ err error }

func (writer workerShortWriter) Write(payload []byte) (int, error) {
	return len(payload) / 2, writer.err
}

func TestWorkerMemoryObserverPreservesDestinationResult(t *testing.T) {
	observer, _, _ := newTestWorkerObserver(t)
	wantErr := errors.New("destination failed")
	observer.destination = workerShortWriter{err: wantErr}
	count, err := observer.Write([]byte("abcdef"))
	if count != 3 || !errors.Is(err, wantErr) {
		t.Fatalf("destination result changed: %d, %v", count, err)
	}
	observer.destination = workerShortWriter{}
	if count, err := observer.Write([]byte("abcdef")); count != 3 || !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("short write not reported: %d, %v", count, err)
	}
}

func TestWorkerMemoryObserverPhaseHeapAndError(t *testing.T) {
	observer, _, samples := newTestWorkerObserver(t)
	observer.capture("operation_completed", indexprogress.Event{Operation: indexprogress.OperationPublishGraph, State: indexprogress.StateCompleted}, true)
	got := readWorkerSamples(t, samples.Bytes())
	if len(got) != 1 || got[0].HeapProfileGCStart != 4 || got[0].HeapProfileGCEnd != 4 {
		t.Fatalf("heap GC boundaries lost: %+v", got)
	}
	if payload, err := os.ReadFile(got[0].HeapProfilePath); err != nil || string(payload) != "test heap" {
		t.Fatalf("heap evidence not written: %q, %v", payload, err)
	}
	wantErr := errors.New("heap failed")
	observer.writeHeap = func(io.Writer) error { return wantErr }
	observer.capture("worker_return", indexprogress.Event{}, true)
	if !errors.Is(observer.sampleError, wantErr) {
		t.Fatalf("heap failure hidden: %v", observer.sampleError)
	}
}

func TestWorkerMemoryObserverJobHighWaterBounds(t *testing.T) {
	observer, _, _ := newTestWorkerObserver(t)
	values := []uint64{100, 100, 120}
	index := 0
	observer.queryJob = func() workerJobMemory {
		index++
		return workerJobMemory{Available: true, PeakJobCommitBytes: values[index-1], ObservedAtUTC: time.Unix(int64(index), 0).UTC().Format(time.RFC3339Nano)}
	}
	first := observer.jobSampleLocked("first")
	second := observer.jobSampleLocked("unchanged")
	third := observer.jobSampleLocked("increased")
	if !first.JobNewHighWater || second.JobNewHighWater || !third.JobNewHighWater || third.PreviousJobPeakCommitBytes != 100 || third.PreviousJobObservationAtUTC != second.Job.ObservedAtUTC {
		t.Fatalf("cumulative observation bounds incorrect: %+v %+v %+v", first, second, third)
	}
}

func TestWorkerMemoryObserverJobQueryFailurePreservesPeak(t *testing.T) {
	observer, _, _ := newTestWorkerObserver(t)
	queries := []workerJobMemory{
		{Available: true, PeakJobCommitBytes: 100, ObservedAtUTC: "first"},
		{Error: "query failed", ObservedAtUTC: "failed"},
		{Available: true, PeakJobCommitBytes: 100, ObservedAtUTC: "recovered"},
		{Available: true, PeakJobCommitBytes: 110, ObservedAtUTC: "increased"},
	}
	observer.queryJob = func() workerJobMemory { value := queries[0]; queries = queries[1:]; return value }
	_ = observer.jobSampleLocked("first")
	failed := observer.jobSampleLocked("failed")
	recovered := observer.jobSampleLocked("recovered")
	increased := observer.jobSampleLocked("increased")
	if failed.Job.Available || recovered.JobNewHighWater || recovered.PreviousJobObservationAtUTC != "first" || !increased.JobNewHighWater {
		t.Fatalf("failed query reset peak bounds: %+v %+v %+v", failed, recovered, increased)
	}
	if observer.jobErrors != 1 || observer.lastJobError != "query failed" || observer.highWater != 110 {
		t.Fatal("query failure was not retained in diagnostic metadata state")
	}
}

func TestWorkerMemoryObserverPollDoesNotReadGoMemory(t *testing.T) {
	observer, _, samples := newTestWorkerObserver(t)
	queried := make(chan struct{}, 1)
	observer.queryJob = func() workerJobMemory {
		select {
		case queried <- struct{}{}:
		default:
		}
		return workerJobMemory{Available: true, PeakJobCommitBytes: 500}
	}
	observer.readMemory = func(*runtime.MemStats) { t.Error("poll unexpectedly read MemStats") }
	stop, stopped := make(chan struct{}), make(chan struct{})
	go observer.pollJob(stop, stopped)
	select {
	case <-queried:
	case <-time.After(2 * time.Second):
		t.Error("Job poll did not run")
	}
	close(stop)
	<-stopped
	got := readWorkerSamples(t, samples.Bytes())
	if len(got) != 1 || got[0].MemStats != nil || got[0].Reason != "job_new_high_water" {
		t.Fatalf("unexpected periodic record: %+v", got)
	}
}

func TestWorkerMemoryObserverDefersJobUntilRequest(t *testing.T) {
	observer, _, samples := newTestWorkerObserver(t)
	observer.jobReady = false
	queries := 0
	observer.queryJob = func() workerJobMemory {
		queries++
		return workerJobMemory{Available: true, PeakJobCommitBytes: 100}
	}
	observer.capture(workerMemoryStart, indexprogress.Event{}, false)
	if queries != 0 || observer.highWater != 0 || observer.jobErrors != 0 {
		t.Fatal("observer queried the inherited Job before parent request")
	}
	reader := workerMemoryInput{source: strings.NewReader("request"), observer: observer}
	var payload [8]byte
	count, err := reader.Read(payload[:3])
	if count != 3 || err != nil || string(payload[:count]) != "req" {
		t.Fatalf("request bytes changed: %q, %d, %v", payload[:count], count, err)
	}
	_, _ = reader.Read(payload[:])
	got := readWorkerSamples(t, samples.Bytes())
	if queries != 1 || len(got) != 2 || !got[0].Job.Pending || got[1].Reason != workerMemoryRequestReceived || got[1].Job.Pending {
		t.Fatalf("request boundary not sampled once: queries=%d, samples=%+v", queries, got)
	}
}

func TestWorkerMemoryDiagnosticModeIsExplicit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "unused")
	t.Setenv(workerMemoryDirectoryEnvironment, path)
	if handled, err := runDiagnosticWorker(nil, strings.NewReader(""), io.Discard); handled || err != nil {
		t.Fatalf("parent path changed: %v, %v", handled, err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("parent created observer evidence: %v", err)
	}
	t.Setenv(workerMemoryDirectoryEnvironment, "")
	var normal, disabled bytes.Buffer
	args := []string{indexprep.WorkerModeArgument}
	_, _ = indexprep.RunWorkerMode(args, strings.NewReader("{"), &normal)
	if handled, err := runDiagnosticWorker(args, strings.NewReader("{"), &disabled); !handled || err != nil || !bytes.Equal(normal.Bytes(), disabled.Bytes()) {
		t.Fatalf("disabled worker path changed: %v, %v", handled, err)
	}
}

func TestWorkerMemoryDiagnosticMinimalWorkerProtocol(t *testing.T) {
	directory := t.TempDir()
	t.Setenv(workerMemoryDirectoryEnvironment, directory)
	args := []string{indexprep.WorkerModeArgument}
	var expected, actual bytes.Buffer
	_, _ = indexprep.RunWorkerMode(args, strings.NewReader("{"), &expected)
	handled, err := runDiagnosticWorker(args, strings.NewReader("{"), &actual)
	if !handled || err != nil || !bytes.Equal(expected.Bytes(), actual.Bytes()) {
		t.Fatalf("instrumentation changed worker protocol: %v, %v", handled, err)
	}
	payload, err := os.ReadFile(filepath.Join(directory, "worker.memory.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	got := readWorkerSamples(t, payload)
	var boundaries []workerMemorySample
	for _, sample := range got {
		if sample.Reason != workerMemoryHighWater {
			boundaries = append(boundaries, sample)
		}
	}
	if len(boundaries) != 3 || boundaries[0].Reason != workerMemoryStart || boundaries[1].Reason != workerMemoryRequestReceived || boundaries[2].Reason != workerMemoryReturn || boundaries[2].HeapProfilePath == "" {
		t.Fatalf("missing actual worker boundaries: %+v", got)
	}
	payload, err = os.ReadFile(filepath.Join(directory, "worker.memory-metadata.json"))
	if err != nil {
		t.Fatal(err)
	}
	var metadata map[string]any
	if err := json.Unmarshal(payload, &metadata); err != nil || metadata["instrumented_run"] != true || metadata["normal_performance_baseline"] != false || metadata["forced_gc_by_observer"] != false {
		t.Fatalf("instrumented boundaries missing: %s, %v", payload, err)
	}
}

func TestWorkerMemoryDiagnosticDoesNotOverwriteEvidence(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "worker.memory.jsonl")
	if err := os.WriteFile(path, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(workerMemoryDirectoryEnvironment, directory)
	var output bytes.Buffer
	if handled, err := runDiagnosticWorker([]string{indexprep.WorkerModeArgument}, strings.NewReader("{"), &output); !handled || err == nil {
		t.Fatalf("existing evidence accepted: %v, %v", handled, err)
	}
	if payload, _ := os.ReadFile(path); string(payload) != "original" || output.Len() != 0 {
		t.Fatal("existing evidence or worker protocol changed")
	}
}
