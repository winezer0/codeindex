package flowhttp

import (
	"context"

	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"

	graphapp "github.com/winezer0/codeindex/projectindex"
)

// nativeFlowReader exposes only public flow methods inside one borrowed read lease.
type nativeFlowReader interface {
	QueryFlowPaths(context.Context, toolscontract.FlowPathRequest) (toolscontract.FlowPathResult, error)
	QueryFlowNeighborhood(context.Context, toolscontract.FlowNeighborhoodRequest) (toolscontract.FlowNeighborhoodResult, error)
}

type nativeFlowResources struct {
	fullValueFlowStatus string
	read                func(context.Context, func(nativeFlowReader) error) error
}

// withNativeFlow pins the prepared index while each query borrows its read-only service.
func withNativeFlow(ctx context.Context, state Workspace, fn func(nativeFlowResources) error) error {
	return state.WithPreparedIndex(ctx, func(index *graphapp.PreparedIndex) error {
		owner := index.Queries
		return fn(nativeFlowResources{fullValueFlowStatus: index.FullValueFlowStatus, read: func(ctx context.Context, fn func(nativeFlowReader) error) error {
			return owner.WithService(ctx, func(service *codequery.Service) error { return fn(service) })
		}})
	})
}

func queryFlowPair(ctx context.Context, state Workspace, request toolscontract.FlowPathRequest) (pairFlowView, error) {
	var native toolscontract.FlowPathResult
	var status string
	err := withNativeFlow(ctx, state, func(resources nativeFlowResources) error {
		status = resources.fullValueFlowStatus
		return resources.read(ctx, func(source nativeFlowReader) error {
			var err error
			native, err = source.QueryFlowPaths(ctx, request)
			return err
		})
	})
	result := presentNativePairFlow(native)
	result.Evidence.FullValueFlowStatus = status
	return result, err
}

func queryFlowNeighborhood(ctx context.Context, state Workspace, request toolscontract.FlowNeighborhoodRequest) (neighborhoodFlowView, error) {
	var native toolscontract.FlowNeighborhoodResult
	var status string
	err := withNativeFlow(ctx, state, func(resources nativeFlowResources) error {
		status = resources.fullValueFlowStatus
		return resources.read(ctx, func(source nativeFlowReader) error {
			var err error
			native, err = source.QueryFlowNeighborhood(ctx, request)
			return err
		})
	})
	result := presentNativeNeighborhoodFlow(native)
	result.Evidence.FullValueFlowStatus = status
	return result, err
}
