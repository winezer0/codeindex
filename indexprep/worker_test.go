package indexprep

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/indexer/buildidentity"
	"github.com/winezer0/codeindex/indexprogress"
)

func TestParseWorkerOptions(t *testing.T) {
	tests := []struct {
		name      string
		isolated  string
		cpu       string
		memory    string
		want      WorkerOptions
		wantError bool
	}{
		{name: "default remains in process"},
		{name: "process isolation", isolated: "true", want: WorkerOptions{Enabled: true}},
		{name: "cpu cap enables process", cpu: "25", want: WorkerOptions{Enabled: true, CPUPercent: 25}},
		{name: "commit cap enables process", memory: "8589934592", want: WorkerOptions{Enabled: true, MemoryCommitLimitBytes: 8589934592}},
		{name: "caps override disabled isolation", isolated: "false", cpu: "100", want: WorkerOptions{Enabled: true, CPUPercent: 100}},
		{name: "invalid boolean", isolated: "sometimes", wantError: true},
		{name: "cpu zero", cpu: "0", wantError: true},
		{name: "cpu above 100 percent", cpu: "101", wantError: true},
		{name: "memory must be positive bytes", memory: "0", wantError: true},
		{name: "memory must be an integer", memory: "8GiB", wantError: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := parseWorkerOptions(test.isolated, test.cpu, test.memory)
			if (err != nil) != test.wantError {
				t.Fatalf("error = %v, wantError %v", err, test.wantError)
			}
			if err == nil && !reflect.DeepEqual(got, test.want) {
				t.Fatalf("options = %+v, want %+v", got, test.want)
			}
		})
	}
}

func TestWorkerRequestRoundTripPreservesIndexConfiguration(t *testing.T) {
	request := DefaultRequest(t.TempDir())
	request.OutputPath = filepath.Join(t.TempDir(), "staged.sqlite")
	request.IndexConfig.MaxWorkers = 3
	request.IndexConfig.ExcludePatterns = []string{"generated/**"}
	request.IndexConfig.Progress = func(indexer.IndexProgress) {}
	encoded, err := encodeWorkerRequest(request, workerGenerate, "")
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := decodeWorkerRequest(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Root != request.Root || decoded.OutputPath != request.OutputPath || decoded.Timeout != request.Timeout ||
		decoded.IndexConfig.MaxWorkers != 3 || !reflect.DeepEqual(decoded.IndexConfig.ExcludePatterns, []string{"generated/**"}) {
		t.Fatalf("round-tripped request = %+v", decoded)
	}
	if _, ok := decoded.IndexConfig.BuildIdentityProvider.(*buildidentity.ManifestProvider); !ok {
		t.Fatalf("build identity provider type = %T", decoded.IndexConfig.BuildIdentityProvider)
	}
	if decoded.IndexConfig.Progress != nil || decoded.IndexConfig.ProgressPublisher != nil {
		t.Fatal("callback or publisher crossed the process protocol")
	}
}

func TestWorkerRequestRejectsCustomBuildIdentityProvider(t *testing.T) {
	request := DefaultRequest(t.TempDir())
	request.IndexConfig.BuildIdentityProvider = buildidentity.ProviderFunc(func(context.Context, buildidentity.Request) (buildidentity.Identity, error) {
		return buildidentity.Identity{}, nil
	})
	if _, err := encodeWorkerRequest(request, workerGenerate, ""); err == nil || err.Error() != workerUnsupportedConfig {
		t.Fatalf("custom provider error = %v", err)
	}
}

func TestRunWorkerModeIgnoresNormalApplicationArguments(t *testing.T) {
	var output []byte
	var buffer byteBuffer
	handled, err := RunWorkerMode([]string{"--help"}, nil, &buffer)
	output = buffer
	if err != nil || handled || len(output) != 0 {
		t.Fatalf("handled=%v error=%v output=%q", handled, err, output)
	}
}

func TestWorkerProgressTransportPreservesElapsedAndClosesInterruptedOperation(t *testing.T) {
	var wire bytes.Buffer
	encoder := json.NewEncoder(&wire)
	started := indexprogress.Event{Phase: indexprogress.PhaseResolve, Operation: indexprogress.OperationResolveUnresolved,
		Execution: 2, State: indexprogress.StateStarted, Total: 8, Unit: indexprogress.UnitFacts}
	if err := encoder.Encode(workerFrame{Type: workerProgress, Progress: &started}); err != nil {
		t.Fatal(err)
	}
	running := started
	running.State, running.Completed = indexprogress.StateRunning, 4
	if err := encoder.Encode(workerFrame{Type: workerProgress, Progress: &running, ProgressElapsedMS: 1750}); err != nil {
		t.Fatal(err)
	}
	var got []indexprogress.Event
	publisher := indexprogress.NewPublisher(func(event indexprogress.Event) { got = append(got, event) })
	_, active, err := readWorkerFrames(&wire, publisher)
	if err != io.EOF || len(active) != 1 {
		t.Fatalf("active operations=%+v error=%v", active, err)
	}
	if len(got) != 2 || got[1].Elapsed != 1750*time.Millisecond {
		t.Fatalf("worker events=%+v", got)
	}
	finishWorkerOperations(publisher, active, indexprogress.StateFailed)
	if len(got) != 3 || got[2].State != indexprogress.StateFailed || got[2].Completed != 4 || got[2].Elapsed < 1750*time.Millisecond {
		t.Fatalf("interrupted operation terminal event=%+v", got)
	}
}

func TestWorkerProgressTransportPreservesPublisherHeartbeats(t *testing.T) {
	var wire bytes.Buffer
	encoder := json.NewEncoder(&wire)
	publisher := indexprogress.NewPublisher(func(event indexprogress.Event) {
		if err := encoder.Encode(workerFrame{Type: workerProgress, Progress: &event, ProgressElapsedMS: event.Elapsed.Milliseconds()}); err != nil {
			t.Errorf("encode worker progress: %v", err)
		}
	})
	operation := publisher.Start(indexprogress.PhaseAudit, indexprogress.OperationAuditGraph, indexprogress.UnitNodes, 0, 0)
	time.Sleep(1100 * time.Millisecond)
	operation.Finish(nil, 0)

	var got []indexprogress.Event
	receiver := indexprogress.NewPublisher(func(event indexprogress.Event) { got = append(got, event) })
	if _, _, err := readWorkerFrames(&wire, receiver); !errors.Is(err, io.EOF) {
		t.Fatalf("read worker frames error = %v, want EOF", err)
	}
	heartbeats := 0
	for _, event := range got {
		if event.State == indexprogress.StateRunning {
			heartbeats++
			if event.Elapsed <= 0 || event.Completed != 0 || event.Total != 0 {
				t.Fatalf("worker heartbeat lost elapsed or changed unknown progress: %+v", event)
			}
		}
	}
	if heartbeats == 0 || got[0].State != indexprogress.StateStarted || got[len(got)-1].State != indexprogress.StateCompleted {
		t.Fatalf("worker lifecycle did not preserve heartbeat and terminal events: %+v", got)
	}
}

func TestCopyExistingIndexRejectsSameFileWithoutTruncatingIt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "index.sqlite")
	if err := os.WriteFile(path, []byte("published-index"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := CopyExistingIndex(t.Context(), path, path); err == nil {
		t.Fatal("copying an index onto itself succeeded")
	}
	content, err := os.ReadFile(path)
	if err != nil || string(content) != "published-index" {
		t.Fatalf("source content = %q, error %v", content, err)
	}
}

type byteBuffer []byte

func (buffer *byteBuffer) Write(data []byte) (int, error) {
	*buffer = append(*buffer, data...)
	return len(data), nil
}
