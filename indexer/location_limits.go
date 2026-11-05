package indexer

import (
	"context"
	"errors"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/dataflow"
	"github.com/winezer0/parser/modelutils/valueflow"
)

const locationConfigurationMissingMessage = "value flow caller repository configuration is unavailable"

// repositoryAsyncLimits selects the actual caller repository's independent communication budget.
func repositoryAsyncLimits(ctx context.Context, repos []RepoConfig, graph graph_store.ContextQueryReader) dataflow.AsyncLimitResolver {
	return func(ownerID string) (int, error) {
		owner, err := graph.GetNodeContext(ctx, ownerID)
		if err != nil {
			return 0, err
		}
		if owner == nil {
			return 0, errors.New(locationConfigurationMissingMessage)
		}
		for _, repo := range repos {
			if repo.Precontext != nil && repoPrefixOf(repo) == owner.RepoPrefix && repo.Precontext.Repo.WorkspaceID == owner.WorkspaceID {
				return repo.Config.ParserOptions.MaxAsyncBindings, nil
			}
		}
		return 0, errors.New(locationConfigurationMissingMessage)
	}
}

// repositoryLocationLimits selects exact workspace/repository policy without substituting another repo's limits.
func repositoryLocationLimits(ctx context.Context, repos []RepoConfig, graph graph_store.ContextQueryReader) dataflow.LocationLimitResolver {
	return func(ownerID string) (valueflow.Limits, error) {
		owner, err := graph.GetNodeContext(ctx, ownerID)
		if err != nil {
			return valueflow.Limits{}, err
		}
		if owner == nil {
			return valueflow.Limits{}, errors.New(locationConfigurationMissingMessage)
		}
		for _, repo := range repos {
			if repo.Precontext != nil && repoPrefixOf(repo) == owner.RepoPrefix && repo.Precontext.Repo.WorkspaceID == owner.WorkspaceID {
				return valueflow.NormalizeLimits(repo.Config.ParserOptions.ValueFlowLimits)
			}
		}
		return valueflow.Limits{}, errors.New(locationConfigurationMissingMessage)
	}
}
