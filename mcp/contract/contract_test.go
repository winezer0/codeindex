package contract

import "testing"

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
