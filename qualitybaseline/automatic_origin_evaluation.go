package qualitybaseline

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"

	"github.com/winezer0/parser/basetypes"
)

// ObservedRelation is the normalized edge evidence used to evaluate a real index.
type ObservedRelation struct {
	ID             string `json:"id,omitempty"`
	SourceFile     string `json:"source_file"`
	SourceLine     int    `json:"source_line"`
	EdgeKind       string `json:"edge_kind"`
	Target         string `json:"target"`
	Origin         string `json:"origin"`
	ResolverReason string `json:"resolver_reason,omitempty"`
	Boundary       bool   `json:"boundary,omitempty"`
}

// ObservedRelationDataset stores normalized relations exported by an index run.
type ObservedRelationDataset struct {
	Version   int                `json:"version"`
	Relations []ObservedRelation `json:"relations"`
}

// LoadObservedRelationDataset parses a normalized index relation export.
func LoadObservedRelationDataset(data []byte) (ObservedRelationDataset, error) {
	var dataset ObservedRelationDataset
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&dataset); err != nil {
		return ObservedRelationDataset{}, fmt.Errorf("decode observed relation dataset: %w", err)
	}
	if dataset.Version != 1 {
		return ObservedRelationDataset{}, fmt.Errorf("unsupported observed relation dataset version %d", dataset.Version)
	}
	for _, relation := range dataset.Relations {
		if relation.SourceFile == "" || relation.SourceLine <= 0 || relation.EdgeKind == "" || relation.Target == "" {
			return ObservedRelationDataset{}, fmt.Errorf("observed relation has incomplete location or identity")
		}
		if !knownOrigin(relation.Origin) {
			return ObservedRelationDataset{}, fmt.Errorf("observed relation uses unknown origin %q", relation.Origin)
		}
	}
	return dataset, nil
}

// LoadObservedRelationDatasetFile loads normalized relations from disk.
func LoadObservedRelationDatasetFile(path string) (ObservedRelationDataset, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return ObservedRelationDataset{}, fmt.Errorf("read observed relation dataset %q: %w", path, err)
	}
	return LoadObservedRelationDataset(data)
}

// ObservedRelationFromEdge converts persisted edge evidence into evaluation input.
func ObservedRelationFromEdge(edge *basetypes.Edge) ObservedRelation {
	if edge == nil {
		return ObservedRelation{}
	}
	return ObservedRelation{
		SourceFile: edge.SourceFile, SourceLine: edge.Line, EdgeKind: string(edge.Kind),
		Target: edge.To, Origin: edge.Origin,
		ResolverReason: edgeStringMeta(edge, basetypes.MetaResolverReason),
		Boundary:       edgeBoolMeta(edge, basetypes.MetaSpeculative) || edgeStringMeta(edge, basetypes.MetaResolverReason) == "unresolved_target",
	}
}

// EvaluateObservedOriginCalibration matches real index edges to reviewed samples.
func EvaluateObservedOriginCalibration(dataset OriginLabelDataset, observed []ObservedRelation) (OriginCalibration, error) {
	if err := ValidateOriginLabelDataset(dataset); err != nil {
		return OriginCalibration{}, err
	}
	labels := make([]OriginLabel, 0, len(dataset.Samples))
	for _, sample := range dataset.Samples {
		if sample.SourceFile == "" || sample.SourceLine <= 0 {
			return OriginCalibration{}, fmt.Errorf("sample %q lacks source location for automatic evaluation", sample.ID)
		}
		if sample.Expected && sample.ExpectedTarget == "" {
			return OriginCalibration{}, fmt.Errorf("sample %q lacks expected target for automatic evaluation", sample.ID)
		}
		label := sample
		matches := matchingObservedRelations(sample, observed)
		for _, relation := range matches {
			if relation.Origin != "" {
				label.Origin = relation.Origin
			}
			if relation.ResolverReason != "" {
				label.ResolverReason = relation.ResolverReason
			}
			if relation.Target != "" {
				label.ObservedTarget = relation.Target
			}
			if relation.Boundary {
				label.BoundaryObserved = true
			}
			if sample.ExpectedTarget == "" || relation.Target == sample.ExpectedTarget {
				label.Observed = true
			}
		}
		labels = append(labels, label)
	}
	return EvaluateOriginCalibration(labels), nil
}

// matchingObservedRelations selects indexed edges at one reviewed call site.
func matchingObservedRelations(sample OriginLabel, observed []ObservedRelation) []ObservedRelation {
	matches := make([]ObservedRelation, 0)
	for _, relation := range observed {
		if relation.SourceFile != sample.SourceFile || relation.SourceLine != sample.SourceLine || relation.EdgeKind != sample.EdgeKind {
			continue
		}
		matches = append(matches, relation)
	}
	return matches
}
