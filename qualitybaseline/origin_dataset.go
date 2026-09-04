package qualitybaseline

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"sort"
)

// OriginLabelDataset is a versioned, reviewable set of relation annotations.
type OriginLabelDataset struct {
	Version     int           `json:"version"`
	Name        string        `json:"name"`
	Description string        `json:"description"`
	DatasetType string        `json:"dataset_type,omitempty"`
	Samples     []OriginLabel `json:"samples"`
}

//go:embed origin_labels.json
var embeddedOriginLabelDataset embed.FS

// LoadOriginLabelDataset parses and validates a JSON annotation set.
func LoadOriginLabelDataset(data []byte) (OriginLabelDataset, error) {
	var dataset OriginLabelDataset
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&dataset); err != nil {
		return OriginLabelDataset{}, fmt.Errorf("decode origin label dataset: %w", err)
	}
	if err := ValidateOriginLabelDataset(dataset); err != nil {
		return OriginLabelDataset{}, err
	}
	return dataset, nil
}

// LoadOriginLabelDatasetFile loads a versioned annotation set from disk.
func LoadOriginLabelDatasetFile(path string) (OriginLabelDataset, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return OriginLabelDataset{}, fmt.Errorf("read origin label dataset %q: %w", path, err)
	}
	return LoadOriginLabelDataset(data)
}

// LoadEmbeddedOriginLabelDataset loads the repository's reviewed baseline.
func LoadEmbeddedOriginLabelDataset() (OriginLabelDataset, error) {
	data, err := embeddedOriginLabelDataset.ReadFile("origin_labels.json")
	if err != nil {
		return OriginLabelDataset{}, fmt.Errorf("read embedded origin label dataset: %w", err)
	}
	return LoadOriginLabelDataset(data)
}

// EvaluateOriginLabelDataset validates and evaluates a complete annotation set.
func EvaluateOriginLabelDataset(dataset OriginLabelDataset) (OriginCalibration, error) {
	if err := ValidateOriginLabelDataset(dataset); err != nil {
		return OriginCalibration{}, err
	}
	return EvaluateOriginCalibration(dataset.Samples), nil
}

// ValidateOriginLabelDataset checks dataset identity, sample uniqueness, and Origin values.
func ValidateOriginLabelDataset(dataset OriginLabelDataset) error {
	if dataset.Version != 1 {
		return fmt.Errorf("unsupported origin label dataset version %d", dataset.Version)
	}
	if dataset.Name == "" {
		return fmt.Errorf("origin label dataset name is required")
	}
	if dataset.DatasetType != "" && dataset.DatasetType != "fixture" && dataset.DatasetType != "real_project" {
		return fmt.Errorf("unsupported origin label dataset type %q", dataset.DatasetType)
	}
	if len(dataset.Samples) == 0 {
		return fmt.Errorf("origin label dataset must contain samples")
	}
	seen := make(map[string]struct{}, len(dataset.Samples))
	for _, sample := range dataset.Samples {
		if sample.ID == "" || sample.Language == "" || sample.EdgeKind == "" || sample.Origin == "" {
			return fmt.Errorf("origin label sample has incomplete identity: %q", sample.ID)
		}
		if _, exists := seen[sample.ID]; exists {
			return fmt.Errorf("duplicate origin label sample %q", sample.ID)
		}
		seen[sample.ID] = struct{}{}
		if !knownOrigin(sample.Origin) {
			return fmt.Errorf("origin label sample %q uses unknown origin %q", sample.ID, sample.Origin)
		}
		if dataset.DatasetType == "real_project" {
			if sample.Repository == "" || sample.Commit == "" || sample.SourceFile == "" || sample.SourceLine <= 0 {
				return fmt.Errorf("real project sample %q requires repository, commit, source_file, and positive source_line", sample.ID)
			}
			if sample.Expected && sample.ExpectedTarget == "" {
				return fmt.Errorf("real project sample %q requires expected_target", sample.ID)
			}
			if sample.Observed && sample.ObservedTarget == "" {
				return fmt.Errorf("real project sample %q requires observed_target", sample.ID)
			}
		}
	}
	return nil
}

// SortedSampleIDs returns deterministic sample identifiers for reporting.
func (dataset OriginLabelDataset) SortedSampleIDs() []string {
	ids := make([]string, 0, len(dataset.Samples))
	for _, sample := range dataset.Samples {
		ids = append(ids, sample.ID)
	}
	sort.Strings(ids)
	return ids
}
