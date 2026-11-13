package graphhttp

import (
	"context"

	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
)

// resolveNodeTypeEvidence borrows the workspace owner for the complete canonical slot query.
func resolveNodeTypeEvidence(ctx context.Context, s Workspace, sourceID string) ([]toolscontract.TypeEvidenceView, error) {
	var result toolscontract.NodeTypeEvidenceResult
	err := s.WithConnectionService(ctx, func(service *codequery.Service, connection workspace.ProjectView) error {
		var err error
		result, err = service.QueryNodeTypeEvidence(ctx, toolscontract.NodeTypeEvidenceRequest{SourceID: sourceID})
		return err
	})
	return result.Views, err
}
