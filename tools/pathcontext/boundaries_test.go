package pathcontext

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

type boundaryPort struct {
	contextStub
	failure string
}

// QueryFlowPaths preserves a failed graph query instead of returning an empty success.
func (p *boundaryPort) QueryFlowPaths(context.Context, toolscontract.FlowPathRequest) (toolscontract.FlowPathResult, error) {
	if p.failure == "flow" {
		return toolscontract.FlowPathResult{}, errors.New("flow failed")
	}
	return toolscontract.FlowPathResult{}, nil
}

// GetEnclosingCallable represents explicit callable resolution failures.
func (p *boundaryPort) GetEnclosingCallable(ctx context.Context, req toolscontract.EnclosingCallableRequest) (toolscontract.EnclosingCallableResult, error) {
	if p.failure == "callable" {
		return toolscontract.EnclosingCallableResult{}, errors.New("callable failed")
	}
	return p.contextStub.GetEnclosingCallable(ctx, req)
}

// ReadFile preserves source failure or an incomplete body without inventing a checked version.
func (p *boundaryPort) ReadFile(ctx context.Context, req toolscontract.ReadFileRequest) (toolscontract.ReadFileResult, error) {
	if p.failure == "read" {
		return toolscontract.ReadFileResult{}, errors.New("read failed")
	}
	result, err := p.contextStub.ReadFile(ctx, req)
	if p.failure == "partial" {
		result.EndLine--
	}
	return result, err
}

// TestPathContextPreservesVersionAndOmissions verifies the public whole-body publication boundary.
func TestPathContextPreservesVersionAndOmissions(t *testing.T) {
	for _, tc := range []struct{ failure, omission string }{
		{"", ""}, {"callable", "callable_not_resolved"}, {"read", "source_read_failed"},
		{"partial", "whole_callable_unavailable"}, {"range", "source_range_missing"},
	} {
		t.Run(tc.failure, func(t *testing.T) {
			p := &boundaryPort{failure: tc.failure, contextStub: contextStub{
				callables: map[string]toolscontract.NodeInfo{"anchor": {ID: "function", FilePath: "file.go", StartLine: 2, EndLine: 3}},
				sources:   map[string]string{"file.go": "first()\nsecond()"},
			}}
			if tc.failure == "range" {
				p.callables["anchor"] = toolscontract.NodeInfo{ID: "function"}
			}
			service, err := New(p, p, p)
			require.NoError(t, err)
			result, err := service.Query(t.Context(), toolscontract.PathContextRequest{Flow: &toolscontract.FlowPathResult{}, SourceIDs: []string{"anchor"}})
			require.NoError(t, err)
			if tc.omission != "" {
				require.Empty(t, result.Callables)
				require.Equal(t, tc.omission, result.Omissions[0].Reason)
				return
			}
			require.Len(t, result.Callables, 1)
			require.Equal(t, "first()\nsecond()", result.Callables[0].Content)
			require.Equal(t, "whole-file-version", result.Callables[0].SnapshotDigest)
		})
	}
	p := &boundaryPort{failure: "flow"}
	_, err := New(nil, p, p)
	require.Error(t, err)
	service, err := New(p, p, p)
	require.NoError(t, err)
	_, err = service.Query(t.Context(), toolscontract.PathContextRequest{})
	require.ErrorIs(t, err, toolscontract.ErrEmptyQuery)
	_, err = service.Query(t.Context(), toolscontract.PathContextRequest{Query: &toolscontract.FlowPathRequest{}})
	require.EqualError(t, err, "flow failed")
}
