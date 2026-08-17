package query

import (
	"context"
	"testing"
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

	status, err := newTestService(t).CodeindexStatus(context.Background())
	if err != nil {
		t.Fatalf("CodeindexStatus: %v", err)
	}
	if status.QueryContractVersion != QueryContractVersion {
		t.Fatalf("query contract = %q, want %q", status.QueryContractVersion, QueryContractVersion)
	}
}
