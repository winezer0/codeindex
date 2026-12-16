package pathmatch

import (
	"context"
	"errors"

	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

const (
	materializationIncomplete     = "rule path: candidate evidence is incomplete"
	materializationSourceRequired = "rule path: node source is required"
)

// NodeSource resolves only missing path nodes inside the caller's current read lease.
type NodeSource interface {
	GetNodes(context.Context, toolscontract.NodeBatchRequest) (toolscontract.NodeBatchResult, error)
}

// Candidate contains portable Rule evidence, without an audit verdict or application report.
// Endpoint indexes refer to the original request, preserving distinct occurrence contexts.
type Candidate struct {
	SourceIndex int                                `json:"source_index"`
	SinkIndex   int                                `json:"sink_index"`
	RootID      string                             `json:"root_id,omitempty"`
	Path        toolscontract.GraphPath            `json:"path"`
	Nodes       map[string]*toolscontract.NodeInfo `json:"nodes,omitempty"`
	Gaps        []toolscontract.Gap                `json:"gaps,omitempty"`
	Annotation  Annotation                         `json:"annotation"`
}

// Candidates preserves usable evidence independently of materialization loss.
type Candidates struct {
	Items          []Candidate `json:"items,omitempty"`
	MissingNodeIDs []string    `json:"missing_node_ids,omitempty"`
	Incomplete     bool        `json:"incomplete"`
}

// PairMaterialization binds a native query result to its original endpoint contexts.
type PairMaterialization struct {
	Request PairRequest
	Result  PairResult
}

// NeighborhoodMaterialization binds root outcomes to the original one-sided contexts.
type NeighborhoodMaterialization struct {
	Request NeighborhoodRequest
	Result  NeighborhoodResult
}

// MaterializePair joins native paths with every corresponding Rule context.
func MaterializePair(ctx context.Context, source NodeSource, input PairMaterialization) (Candidates, error) {
	if input.Request.Rule == nil {
		return Candidates{}, errors.New(ruleRequired)
	}
	if expected := input.Request.Options.ExpectedSnapshotIdentity; expected != "" && expected != input.Result.SnapshotIdentity {
		return Candidates{Incomplete: true}, toolscontract.ErrRevisionMismatch
	}
	endpoints := append(append([]Endpoint(nil), input.Request.Sources...), input.Request.Sinks...)
	nodes, missing, err := materializationNodes(ctx, source, input.Result.FlowEvidence, endpoints)
	result := Candidates{MissingNodeIDs: missing, Incomplete: err != nil || input.Result.EndpointsIncomplete || input.Result.Truncated}
	for _, pair := range input.Result.Pairs {
		if pair.State != toolscontract.FlowPairFound && pair.State != toolscontract.FlowPairNoPath {
			result.Incomplete = true
		}
	}
	if nodes == nil {
		return result, err
	}
	for _, path := range input.Result.Paths {
		if input.Request.Rule.GetMode() == rule.ModeTF && path.Classification == toolscontract.FlowPathExecutionOnly {
			continue
		}
		from, to := pathBounds(path)
		for sourceIndex, start := range input.Request.Sources {
			if start.ID == "" || start.ID != from {
				continue
			}
			for sinkIndex, end := range input.Request.Sinks {
				if end.ID != to || !slotsAllowPath(path, start, end) {
					continue
				}
				candidate := materializeCandidate(path, start, nodes, pairGaps(input.Result, from, to), input.Request.Rule)
				candidate.SourceIndex, candidate.SinkIndex = sourceIndex, sinkIndex
				if !candidate.Annotation.Sanitized {
					result.Items = append(result.Items, candidate)
				}
			}
		}
	}
	return result, err
}

// MaterializeNeighborhood retains a root-only candidate when bounded exploration found no usable path.
func MaterializeNeighborhood(ctx context.Context, source NodeSource, input NeighborhoodMaterialization) (Candidates, error) {
	if input.Request.Rule == nil {
		return Candidates{}, errors.New(ruleRequired)
	}
	if expected := input.Request.Options.ExpectedSnapshotIdentity; expected != "" && expected != input.Result.SnapshotIdentity {
		return Candidates{Incomplete: true}, toolscontract.ErrRevisionMismatch
	}
	nodes, missing, err := materializationNodes(ctx, source, input.Result.FlowEvidence, input.Request.Endpoints)
	result := Candidates{MissingNodeIDs: missing, Incomplete: err != nil || input.Result.EndpointsIncomplete || input.Result.Truncated}
	if input.Result.EntrypointDiscovery != nil && input.Result.EntrypointDiscovery.Truncated {
		result.Incomplete = true
	}
	for _, root := range input.Result.Roots {
		if root.State != toolscontract.FlowRootFound && root.State != toolscontract.FlowRootNoPath {
			result.Incomplete = true
		}
	}
	if nodes == nil {
		return result, err
	}
	for index, endpoint := range input.Request.Endpoints {
		if endpoint.ID == "" {
			continue
		}
		start := len(result.Items)
		gaps := rootGaps(input.Result, endpoint.ID)
		for _, path := range input.Result.Paths {
			from, to := pathBounds(path)
			if (input.Request.SourceSide && from != endpoint.ID) || (!input.Request.SourceSide && to != endpoint.ID) || len(path.Edges) == 0 {
				continue
			}
			prefix := endpoint
			if !input.Request.SourceSide {
				prefix.Prefix = nil
			}
			candidate := materializeCandidate(path, prefix, nodes, neighborhoodPathGaps(gaps, path), nil)
			candidate.SourceIndex, candidate.SinkIndex = -1, index
			if input.Request.SourceSide {
				candidate.SourceIndex, candidate.SinkIndex = index, -1
			}
			result.Items = append(result.Items, candidate)
		}
		if len(result.Items) == start {
			candidate := materializeCandidate(toolscontract.GraphPath{NodeIDs: []string{endpoint.ID}, Classification: toolscontract.FlowPathCandidate}, Endpoint{Endpoint: endpoint.Endpoint.Clone()}, nodes, gaps, nil)
			// Root-only evidence must not fabricate a traversed prefix.
			candidate.Path.Edges = nil
			candidate.Path.NodeIDs = []string{endpoint.ID}
			candidate.Annotation = Annotation{}
			candidate.SourceIndex, candidate.SinkIndex = -1, index
			if input.Request.SourceSide {
				candidate.SourceIndex, candidate.SinkIndex = index, -1
			}
			result.Items = append(result.Items, candidate)
		}
	}
	return result, err
}
