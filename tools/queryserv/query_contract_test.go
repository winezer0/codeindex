package queryserv

import (
	"context"
	"testing"

	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
)

func TestQueryContractStableValues(t *testing.T) {
	tests := []struct {
		name string
		got  string
		want string
	}{
		{name: "version", got: toolscontract.QueryContractVersion, want: "codeindex-query-v86-full-file-snapshots"},
		{name: "limit", got: toolscontract.TruncationReasonLimit, want: "limit"},
		{name: "maximum depth", got: toolscontract.TruncationReasonMaxDepth, want: "max_depth"},
		{name: "scan budget", got: toolscontract.TruncationReasonScanBudget, want: "scan_budget"},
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
	if status.QueryContractVersion != toolscontract.QueryContractVersion {
		t.Fatalf("query contract = %q, want %q", status.QueryContractVersion, toolscontract.QueryContractVersion)
	}
}
