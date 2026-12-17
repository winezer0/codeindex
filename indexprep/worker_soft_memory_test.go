package indexprep

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
)

const testWorkerGoMemoryBudget = 3840 << 20

func TestWorkerGoMemoryOptions(t *testing.T) {
	t.Setenv(WorkerProcessEnvironment, "")
	t.Setenv(WorkerCPUPercentEnvironment, "")
	t.Setenv(WorkerCommitBytesEnvironment, "")
	for _, tt := range []struct {
		name, value, hard string
		want              int64
		bad               bool
	}{
		{name: "not set"},
		{name: "opt in enables isolation", value: " 4026531840 ", want: testWorkerGoMemoryBudget},
		{name: "independent hard limit", value: "4026531840", hard: "12884901888", want: testWorkerGoMemoryBudget},
		{name: "equal hard rejected", value: "4026531840", hard: "4026531840", bad: true},
		{name: "over hard rejected", value: "4026531840", hard: "4026531839", bad: true},
		{name: "non-positive rejected", value: "0", bad: true},
		{name: "negative rejected", value: "-1", bad: true},
		{name: "invalid units rejected", value: "3840MiB", bad: true},
		{name: "overflow rejected", value: "9223372036854775808", bad: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(WorkerGoMemorySoftBytesEnvironment, tt.value)
			t.Setenv(WorkerCommitBytesEnvironment, tt.hard)
			got, err := WorkerOptionsFromEnvironment()
			if (err != nil) != tt.bad || got.GoMemorySoftLimitBytes != tt.want || (!tt.bad && got.Enabled != (tt.want > 0)) {
				t.Fatalf("options = %+v, %v", got, err)
			}
		})
	}
}

type budgetRecordingWriter struct {
	bytes.Buffer
	observed int64
}

func (w *budgetRecordingWriter) Write(payload []byte) (int, error) {
	w.observed = debug.SetMemoryLimit(-1)
	return w.Buffer.Write(payload)
}

func TestWorkerGoMemoryBudgetAppliesOnlyDuringWorkerDispatch(t *testing.T) {
	before := debug.SetMemoryLimit(-1)
	req := DefaultRequest(t.TempDir())
	req.OutputPath = filepath.Join(t.TempDir(), "staged.sqlite")
	for _, desired := range []int64{0, testWorkerGoMemoryBudget, -1} {
		// A valid request with an unsupported action allows observing the
		// writer under the active budget without creating an index.
		input, err := encodeWorkerRequest(req, "test-action", "")
		if err != nil {
			t.Fatal(err)
		}
		input.GoMemorySoftLimitBytes = desired
		payload, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		out := &budgetRecordingWriter{}
		handled, err := RunWorkerMode([]string{WorkerModeArgument}, bytes.NewReader(payload), out)
		want := before
		if desired > 0 {
			want = desired
		}
		if !handled || err != nil || out.observed != want || debug.SetMemoryLimit(-1) != before {
			t.Fatalf("wanted %d during dispatch and %d after; handled=%v, observed=%d, err=%v", want, before, handled, out.observed, err)
		}
		if desired < 0 && !strings.Contains(out.String(), "invalid worker Go soft memory budget") {
			t.Fatalf("negative request was not rejected: %s", out.String())
		}
	}
}
