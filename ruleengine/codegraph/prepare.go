// Package codegraph composes CODE occurrence bindings with native Rule flow capabilities.
package codegraph

import (
	"context"
	"errors"

	"github.com/winezer0/codeindex/ruleengine/codeanchor"
	"github.com/winezer0/codeindex/ruleengine/codematch"
	"github.com/winezer0/codeindex/ruleengine/pathmatch"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/ruleengine/valueendpoint"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

const (
	contextRequired = "rule code graph: context is required"
	sourceRequired  = "rule code graph: query source is required"
	unsupportedRule = "rule code graph: a CODE call or taint rule is required"
	discoveryPaths  = 100
)

// Source borrows range resolution and slot discovery from one public service lease.
type Source interface {
	codeanchor.Source
	valueendpoint.Source
	SnapshotIdentity(context.Context) (string, error)
}

// Request prepares already scanned text occurrences without repeating the source scan.
type Request struct {
	Rule       *rule.Rule
	Matches    []codematch.Match
	SourceRoot string
	Scope      toolscontract.ScopeFilter
}

// Occurrence preserves every input position, including unprocessed or graph-unbound text.
type Occurrence struct {
	Resolution       codeanchor.Resolution `json:"resolution"`
	Bindings         []codeanchor.Binding  `json:"bindings,omitempty"`
	ExcludedBindings []int                 `json:"excluded_bindings,omitempty"`
	Processed        bool                  `json:"processed"`
}

// Endpoint associates a prepared graph identity with one original text interpretation.
type Endpoint struct {
	pathmatch.Endpoint
	MatchIndex   int `json:"match_index"`
	BindingIndex int `json:"binding_index"`
}

// Prepared keeps text, graph identity and incomplete work as separate evidence.
type Prepared struct {
	SnapshotIdentity string                                `json:"snapshot_identity"`
	Occurrences      []Occurrence                          `json:"occurrences"`
	Sources          []Endpoint                            `json:"sources,omitempty"`
	Sinks            []Endpoint                            `json:"sinks,omitempty"`
	Incomplete       bool                                  `json:"incomplete"`
	ContextFailure   *valueendpoint.IncompleteContextError `json:"context_failure,omitempty"`
}

// Prepare resolves CODE evidence and normalizes slots without resolving NODE rule selectors.
func Prepare(ctx context.Context, source Source, request Request) (result Prepared, err error) {
	result = Prepared{Occurrences: make([]Occurrence, len(request.Matches))}
	defer retainFailure(&result, &err)
	if err := validate(ctx, source, request.Rule); err != nil {
		result.Incomplete = true
		return result, err
	}
	identity, err := source.SnapshotIdentity(ctx)
	result.SnapshotIdentity = identity
	if err != nil || identity == "" {
		result.Incomplete = true
		if err == nil {
			err = toolscontract.ErrRevisionMismatch
		}
		return result, err
	}
	for index := range request.Matches {
		if err := prepareOccurrence(ctx, source, request, index, &result); err != nil {
			result.Incomplete = true
			return result, err
		}
	}
	return result, nil
}

// validate rejects unsupported composition before borrowing graph evidence.
func validate(ctx context.Context, source Source, current *rule.Rule) error {
	if ctx == nil {
		return errors.New(contextRequired)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if source == nil {
		return errors.New(sourceRequired)
	}
	if current == nil || current.GetLocate() != rule.LocateCode || (current.GetMode() != rule.ModeCF && current.GetMode() != rule.ModeTF) {
		return errors.New(unsupportedRule)
	}
	return nil
}
