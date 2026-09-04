package graph_store

import (
	"context"

	"github.com/winezer0/codeindex/analysiscontract"
)

// CurrentAnalysisRevision combines graph mutation state with the analysis
// contract that interprets the graph.
func CurrentAnalysisRevision(ctx context.Context, reader ContextProjectionRevisionReader) (analysiscontract.Revision, error) {
	if reader == nil {
		return analysiscontract.Revision{}, ErrContextReaderUnavailable
	}
	if validator, ok := reader.(ContextAnalysisContractValidator); ok {
		if err := validator.ValidateAnalysisContractContext(ctx); err != nil {
			return analysiscontract.Revision{}, err
		}
	}
	projection, err := reader.ProjectionRevisionContext(ctx)
	if err != nil {
		return analysiscontract.Revision{}, err
	}
	return analysiscontract.Current(projection), nil
}
