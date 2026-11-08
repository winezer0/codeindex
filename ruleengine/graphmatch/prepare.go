// Package graphmatch prepares NODE Rule contexts using the public native read capabilities.
package graphmatch

import (
	"context"
	"errors"

	"github.com/winezer0/codeindex/ruleengine/endpoint"
	"github.com/winezer0/codeindex/ruleengine/entrypoint"
	"github.com/winezer0/codeindex/ruleengine/pathmatch"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/ruleengine/valueendpoint"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

const (
	contextRequired              = "rule graph preparation: context is required"
	sourceRequired               = "rule graph preparation: query source is required"
	ruleRequired                 = "rule graph preparation: rule is required"
	unsupportedRule              = "rule graph preparation: a NODE call or taint rule is required"
	endpointsRequired            = "rule graph preparation: sources or sinks are required"
	defaultDiscoveryPaths        = 100
	incompletePreparationMessage = "rule graph preparation: endpoint preparation is incomplete"
)

// PreparationIncompleteCode identifies preserved native endpoint preparation failures.
const PreparationIncompleteCode = "rule_preparation_incomplete"

// Source composes existing read contracts; it owns no runtime, write capability or traversal.
type Source interface {
	endpoint.Source
	valueendpoint.Source
	toolscontract.CatalogService
	SnapshotIdentity(context.Context) (string, error)
}

// Request bounds identity selection and value preparation inside the caller's active read pass.
type Request struct {
	Rule          *rule.Rule
	Scope         toolscontract.ScopeFilter
	EndpointLimit int
	Discovery     valueendpoint.DiscoveryOptions
}

// SymbolSelection retains selector identity evidence independently of its admitted graph contexts.
type SymbolSelection struct {
	Selector string            `json:"selector"`
	Role     rule.EndpointRole `json:"role"`
	Result   endpoint.Result   `json:"result"`
}

// ExternalSelection retains the persisted relation and handler evidence for an external source.
type ExternalSelection struct {
	Selector string            `json:"selector"`
	Result   entrypoint.Result `json:"result"`
}

// Prepared separates source identity, traversal identity and unresolved selection evidence.
type Prepared struct {
	SnapshotIdentity string                                `json:"snapshot_identity"`
	Sources          []pathmatch.Endpoint                  `json:"sources,omitempty"`
	Sinks            []pathmatch.Endpoint                  `json:"sinks,omitempty"`
	Symbols          []SymbolSelection                     `json:"symbols,omitempty"`
	External         []ExternalSelection                   `json:"external,omitempty"`
	ContextFailure   *valueendpoint.IncompleteContextError `json:"context_failure,omitempty"`
	Incomplete       bool                                  `json:"incomplete"`
}

// PreparationError retains prepared native evidence across finding-only application APIs.
type PreparationError struct {
	Result Prepared
	Cause  error
}

// Error preserves the original operation's diagnostic text.
func (err *PreparationError) Error() string {
	if err.Cause != nil {
		return err.Cause.Error()
	}
	return incompletePreparationMessage
}

// Unwrap preserves the original native error classification.
func (err *PreparationError) Unwrap() error { return err.Cause }

// Prepare resolves both declared sides and normalizes their value slots without executing a flow query.
func Prepare(ctx context.Context, source Source, request Request) (Prepared, error) {
	if err := validate(ctx, source, request.Rule); err != nil {
		return Prepared{}, err
	}
	var result Prepared
	identity, err := source.SnapshotIdentity(ctx)
	if err != nil {
		return failed(result, err)
	}
	result.SnapshotIdentity = identity
	if identity == "" {
		return failed(result, toolscontract.ErrRevisionMismatch)
	}
	sources, err := resolveSide(ctx, source, request, rule.EndpointSource, &result)
	result.Sources = sources
	if err != nil {
		return failed(result, err)
	}
	sinks, err := resolveSide(ctx, source, request, rule.EndpointSink, &result)
	result.Sinks = sinks
	if err != nil {
		return failed(result, err)
	}
	result.Sources, err = normalizeSide(ctx, source, request, result.Sources, true)
	if err != nil {
		return failed(result, err)
	}
	result.Sinks, err = normalizeSide(ctx, source, request, result.Sinks, false)
	if err != nil {
		return failed(result, err)
	}
	return result, nil
}

// validate rejects invalid composition boundaries before making native queries.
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
	if current == nil {
		return errors.New(ruleRequired)
	}
	if current.GetLocate() != rule.LocateNode || (current.GetMode() != rule.ModeCF && current.GetMode() != rule.ModeTF) {
		return errors.New(unsupportedRule)
	}
	if len(current.Sources) == 0 && len(current.Sinks) == 0 {
		return errors.New(endpointsRequired)
	}
	return nil
}

// failed preserves partial preparation without exposing it as a complete empty match set.
func failed(result Prepared, cause error) (Prepared, error) {
	result.Incomplete = true
	var contextFailure *valueendpoint.IncompleteContextError
	if errors.As(cause, &contextFailure) {
		result.ContextFailure = contextFailure
	}
	return result, &PreparationError{Result: result, Cause: cause}
}
