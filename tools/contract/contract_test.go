package contract

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/winezer0/parser/basetypes"
)

func TestQueryContractStableValues(t *testing.T) {
	tests := []struct {
		name string
		got  string
		want string
	}{
		{name: "version", got: QueryContractVersion, want: "codeindex-query-v2"},
		{name: "limit", got: TruncationReasonLimit, want: "limit"},
		{name: "maximum depth", got: TruncationReasonMaxDepth, want: "max_depth"},
		{name: "scan budget", got: TruncationReasonScanBudget, want: "scan_budget"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if test.got != test.want {
				t.Fatalf("value = %q, want %q", test.got, test.want)
			}
		})
	}
}

func TestErrorCodeStableTransportValues(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{name: "cancelled", err: context.Canceled, want: "cancelled"},
		{name: "deadline", err: context.DeadlineExceeded, want: "deadline_exceeded"},
		{name: "capability", err: ErrCapabilityUnavailable, want: "capability_unavailable"},
		{name: "backend", err: WrapBackendError("query", errors.New("closed")), want: "backend_unavailable"},
		{name: "internal", err: errors.New("unexpected"), want: "internal_error"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := ErrorCode(test.err); got != test.want {
				t.Fatalf("ErrorCode(%v) = %q, want %q", test.err, got, test.want)
			}
		})
	}
	if got := ErrorCode(nil); got != "" {
		t.Fatalf("ErrorCode(nil) = %q, want empty", got)
	}
}

func TestQueryErrorsAreDistinct(t *testing.T) {
	tests := []struct {
		name string
		err  error
	}{
		{name: "nil store", err: ErrNilStore},
		{name: "empty query", err: ErrEmptyQuery},
		{name: "node not found", err: ErrNodeNotFound},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if test.err == nil {
				t.Fatal("error is nil")
			}
		})
	}
	if ErrNilStore == ErrEmptyQuery || ErrNilStore == ErrNodeNotFound || ErrEmptyQuery == ErrNodeNotFound {
		t.Fatal("query errors must be distinct")
	}
}

func TestCallPathGapJSONPreservesEvidenceAndUnknownLowerBound(t *testing.T) {
	value := Gap{
		Code: "dynamic_dispatch_boundary", BreakpointNodeID: "caller", TargetNodeID: "sink",
		DispatchReason: "ambiguous_candidates", CandidateNodeIDs: []string{"impl-a"},
		EvidenceEdges: []EdgeInfo{{From: "caller", To: "iface", Kind: basetypes.EdgeReferences}},
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	text := string(encoded)
	for _, field := range []string{"breakpoint_node_id", "target_node_id", "dispatch_reason", "candidate_node_ids", "evidence_edges"} {
		if !strings.Contains(text, `"`+field+`"`) {
			t.Fatalf("JSON = %s, missing %s", text, field)
		}
	}
	if !strings.Contains(text, `"lower_bound":null`) {
		t.Fatalf("JSON = %s, want null lower_bound", text)
	}
}

func TestCallPathDispatchOptionIsTriState(t *testing.T) {
	var omitted CallPathRequest
	encoded, err := json.Marshal(omitted)
	if err != nil {
		t.Fatalf("Marshal omitted request: %v", err)
	}
	if strings.Contains(string(encoded), "include_dispatch") {
		t.Fatalf("omitted request JSON = %s, want no include_dispatch field", encoded)
	}
	var decoded CallPathRequest
	if err := json.Unmarshal([]byte(`{"include_dispatch":false}`), &decoded); err != nil {
		t.Fatalf("Unmarshal explicit false: %v", err)
	}
	if decoded.IncludeDispatch == nil || *decoded.IncludeDispatch {
		t.Fatalf("decoded IncludeDispatch = %v, want explicit false", decoded.IncludeDispatch)
	}
}
