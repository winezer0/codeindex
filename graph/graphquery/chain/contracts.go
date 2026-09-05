package chain

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
)

type RawVulnerabilityResult = graphquery.RawVulnerabilityResult
type SourceFile = graphquery.SourceFile
type SourceSpan = graphquery.SourceSpan
type SourceLine = graphquery.SourceLine
type SourceSnippet = graphquery.SourceSnippet
type SourceProvider = graphquery.SourceProvider
type NodeSnapshot = graphquery.NodeSnapshot
type VulnerabilityEndpoint = graphquery.VulnerabilityEndpoint
type ChainHop = graphquery.ChainHop
type VulnerabilityChain = graphquery.VulnerabilityChain
type HydrateOptions = graphquery.HydrateOptions
type QueryRequest = graphquery.QueryRequest
type QueryResult = graphquery.QueryResult
type Path = graphquery.Path
type SeedCandidate = graphquery.SeedCandidate
type SeedQueryResult = graphquery.SeedQueryResult
type TraversalQuery = graphquery.TraversalQuery
type Policy = querypolicy.Policy
type Budget = querypolicy.Budget

const (
	DirectionForward       = querypolicy.DirectionForward
	DirectionReverse       = querypolicy.DirectionReverse
	DirectionBidirectional = querypolicy.DirectionBidirectional
)

// PathHydrator expands graph IDs into metadata and optional source snippets.
type PathHydrator struct {
	reader  graph_store.ContextQueryReader
	source  SourceProvider
	options HydrateOptions
}

func contextError(ctx context.Context) error {
	if ctx == nil {
		return graph_store.ErrNilContext
	}
	return ctx.Err()
}

// NewPathHydrator creates a context-aware chain hydrator.
func NewPathHydrator(reader graph_store.ContextQueryReader, source SourceProvider, options ...HydrateOptions) *PathHydrator {
	configured := HydrateOptions{IncludeDefinitions: true, IncludeCallSites: true}
	if len(options) > 0 {
		configured = options[0]
	}
	return &PathHydrator{reader: reader, source: source, options: configured}
}
