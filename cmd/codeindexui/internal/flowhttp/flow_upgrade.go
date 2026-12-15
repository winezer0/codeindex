package flowhttp

import (
	"context"

	"github.com/winezer0/codeindex/graph/enrichment"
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
	budget            enrichment.FullValueFlowBudget
	read              func(context.Context, func(nativeFlowReader) error) error
	capabilities      enrichment.QueryCapabilities
	onUpgradeStatuses func([]enrichment.FullValueFlowUpgradeStatus)
}

// withNativeFlow pins the project owner across reads and publication, never a read lease across mutation.
func withNativeFlow(ctx context.Context, state Workspace, fn func(nativeFlowResources) error) error {
	return state.WithPreparedIndex(ctx, func(index *graphapp.PreparedIndex) error {
		owner := index.Queries
		resources := nativeFlowResources{budget: index.ValueFlowBudget, read: func(ctx context.Context, fn func(nativeFlowReader) error) error {
			return owner.WithService(ctx, func(service *codequery.Service) error { return fn(service) })
		}}
		if coordinator := index.Enhancement; coordinator != nil {
			resources.capabilities = enrichment.QueryCapabilities{FullValueFlow: coordinator, BudgetedFullValue: coordinator, CandidateResolver: coordinator, UpgradeStatus: coordinator}
		}
		return fn(resources)
	})
}

// queryFlowPairWithUpgrade delegates native queries and converts only the final HTTP evidence.
func queryFlowPairWithUpgrade(ctx context.Context, state Workspace, request toolscontract.FlowPathRequest) (pairFlowView, error) {
	var native toolscontract.FlowPathResult
	var statuses []enrichment.FullValueFlowUpgradeStatus
	err := withNativeFlow(ctx, state, func(resources nativeFlowResources) error {
		var err error
		resources.onUpgradeStatuses = func(value []enrichment.FullValueFlowUpgradeStatus) { statuses = value }
		native, err = runNativePairFlow(ctx, resources, request)
		return err
	})
	result := presentNativePairFlow(native)
	result.Evidence.UpgradeStatuses = statuses
	return result, err
}

func runNativePairFlow(ctx context.Context, resources nativeFlowResources, request toolscontract.FlowPathRequest) (toolscontract.FlowPathResult, error) {
	var result toolscontract.FlowPathResult
	err := enrichment.RunFullValueFlowQuery(ctx, resources.capabilities, enrichment.FullValueFlowRetry{
		Budget:                resources.budget,
		OnUpgradeStatuses:     resources.onUpgradeStatuses,
		EndpointIDs:           append(append([]string(nil), request.SourceIDs...), request.TargetIDs...),
		OnDiscoveryIncomplete: func(loss toolscontract.QueryTruncation) { enrichment.RetainPairFlowDiscovery(&result, loss) },
		Query: func(ctx context.Context) (bool, error) {
			err := resources.read(ctx, func(source nativeFlowReader) error {
				var err error
				result, err = source.QueryFlowPaths(ctx, request)
				return err
			})
			return request.ExpectedRevision == "" && request.ExpectedSnapshotIdentity == "" && enrichment.PairFlowRetryEligible(request.Profile, result), err
		},
	})
	return result, err
}

// queryFlowNeighborhoodWithUpgrade uses the same native policy for one-sided queries.
func queryFlowNeighborhoodWithUpgrade(ctx context.Context, state Workspace, request toolscontract.FlowNeighborhoodRequest) (neighborhoodFlowView, error) {
	var native toolscontract.FlowNeighborhoodResult
	var statuses []enrichment.FullValueFlowUpgradeStatus
	err := withNativeFlow(ctx, state, func(resources nativeFlowResources) error {
		var err error
		resources.onUpgradeStatuses = func(value []enrichment.FullValueFlowUpgradeStatus) { statuses = value }
		native, err = runNativeNeighborhoodFlow(ctx, resources, request)
		return err
	})
	result := presentNativeNeighborhoodFlow(native)
	result.Evidence.UpgradeStatuses = statuses
	return result, err
}

func runNativeNeighborhoodFlow(ctx context.Context, resources nativeFlowResources, request toolscontract.FlowNeighborhoodRequest) (toolscontract.FlowNeighborhoodResult, error) {
	var result toolscontract.FlowNeighborhoodResult
	err := enrichment.RunFullValueFlowQuery(ctx, resources.capabilities, enrichment.FullValueFlowRetry{
		Budget:                resources.budget,
		OnUpgradeStatuses:     resources.onUpgradeStatuses,
		EndpointIDs:           request.RootIDs,
		OnDiscoveryIncomplete: func(loss toolscontract.QueryTruncation) { enrichment.RetainNeighborhoodFlowDiscovery(&result, loss) },
		Query: func(ctx context.Context) (bool, error) {
			err := resources.read(ctx, func(source nativeFlowReader) error {
				var err error
				result, err = source.QueryFlowNeighborhood(ctx, request)
				return err
			})
			return request.ExpectedRevision == "" && request.ExpectedSnapshotIdentity == "" && enrichment.FlowRetryEligible(request.Profile, result.FlowEvidence), err
		},
	})
	return result, err
}
