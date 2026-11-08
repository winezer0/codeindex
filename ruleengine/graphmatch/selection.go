package graphmatch

import (
	"context"
	"errors"
	"strings"

	"github.com/winezer0/codeindex/ruleengine/endpoint"
	"github.com/winezer0/codeindex/ruleengine/entrypoint"
	"github.com/winezer0/codeindex/ruleengine/pathmatch"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/ruleengine/valueendpoint"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// resolveSide retains source/sink selection loss even when no valid node was admitted.
func resolveSide(ctx context.Context, source Source, request Request, role rule.EndpointRole, result *Prepared) ([]pathmatch.Endpoint, error) {
	patterns, filters := request.Rule.Sinks, request.Rule.SinkFilters
	if role == rule.EndpointSource {
		patterns, filters = request.Rule.Sources, request.Rule.SourceFilters
	}
	var selected []pathmatch.Endpoint
	incomplete := false
	for _, selector := range patterns {
		if err := ctx.Err(); err != nil {
			return selected, err
		}
		var contexts []pathmatch.Endpoint
		var loss bool
		var err error
		if role == rule.EndpointSource && entrypoint.IsSelector(selector) {
			contexts, loss, err = resolveExternal(ctx, source, request, selector, result)
		} else {
			contexts, loss, err = resolveSymbols(ctx, source, request, SymbolSelection{Selector: selector, Role: role}, result)
		}
		incomplete = incomplete || loss
		for _, candidate := range contexts {
			if candidate.Node != nil && filters.Allows(string(candidate.Node.Kind), candidate.Node.Package) {
				selected = append(selected, candidate)
			}
		}
		if err != nil {
			return markIncomplete(selected, true), err
		}
	}
	result.Incomplete = result.Incomplete || incomplete
	return markIncomplete(selected, incomplete && len(patterns) > 0), nil
}

// resolveExternal preserves legitimate bounded entries while refusing backend or identity failures.
func resolveExternal(ctx context.Context, source Source, request Request, selector string, result *Prepared) ([]pathmatch.Endpoint, bool, error) {
	scope := request.Scope
	catalogScope := toolscontract.CatalogScope{WorkspaceID: scope.WorkspaceID, RepoPrefix: scope.RepoPrefix, ProjectID: scope.ProjectID, ScopeID: scope.ScopeID}
	if scope.Package != "" {
		catalogScope.Packages = []string{scope.Package}
	}
	resolved, err := entrypoint.Resolve(ctx, source, entrypoint.Request{Selector: selector, Scope: catalogScope, Languages: request.Rule.Languages, Limit: request.EndpointLimit})
	result.External = append(result.External, ExternalSelection{Selector: selector, Result: resolved})
	var contexts []pathmatch.Endpoint
	for _, entry := range resolved.Entries {
		if !languageAllowed(entry.Handler.Language, request.Rule.Languages, request.Scope.Language) {
			continue
		}
		prefix := make([]*toolscontract.EdgeInfo, len(entry.Prefix))
		for index := range entry.Prefix {
			edge := toolscontract.CloneEdgeInfo(entry.Prefix[index])
			prefix[index] = &edge
		}
		contexts = append(contexts, pathmatch.Endpoint{Endpoint: valueendpoint.Endpoint{ID: entry.Handler.ID, Node: &entry.Source, Owner: &entry.Handler, Prefix: prefix}})
	}
	var incomplete *entrypoint.IncompleteResolutionError
	if errors.As(err, &incomplete) && incomplete.Cause == nil {
		err = nil
	}
	return contexts, resolved.Incomplete, err
}

// resolveSymbols uses native language-constrained identities without promoting diagnostic suggestions.
func resolveSymbols(ctx context.Context, source Source, request Request, selection SymbolSelection, result *Prepared) ([]pathmatch.Endpoint, bool, error) {
	queries, err := symbolRequests(request, selection.Selector, selection.Role)
	if err != nil {
		return nil, false, err
	}
	var selected []pathmatch.Endpoint
	incomplete := false
	seen := make(map[string]bool)
	for _, query := range queries {
		resolve := endpoint.Resolve
		if selection.Role == rule.EndpointSink && request.Rule.GetMode() == rule.ModeCF && len(request.Rule.Sources) == 0 {
			resolve = endpoint.Discover
		}
		resolved, err := resolve(ctx, source, query)
		selection.Result = resolved
		result.Symbols = append(result.Symbols, selection)
		incomplete = incomplete || resolved.Incomplete
		for _, candidate := range resolved.Candidates {
			node := candidate.Node
			if !languageAllowed(node.Language, request.Rule.Languages, request.Scope.Language) {
				continue
			}
			if !seen[node.ID] {
				seen[node.ID] = true
				selected = append(selected, pathmatch.Endpoint{Endpoint: valueendpoint.Endpoint{RootID: node.ID, ID: node.ID, Node: &node, Owner: &node, Origin: valueendpoint.EndpointOriginDirect}})
			}
		}
		if err != nil {
			return selected, true, err
		}
	}
	return selected, incomplete, nil
}

// symbolRequests uses one pattern enumeration or one exact identity request per declared language.
func symbolRequests(request Request, selector string, role rule.EndpointRole) ([]endpoint.Request, error) {
	_, pattern, err := rule.CompileEndpointSelector(selector)
	if err != nil {
		return nil, err
	}
	base := endpoint.Request{Selector: selector, Scope: request.Scope, Limit: request.EndpointLimit, PatternLanguages: request.Rule.Languages}
	base.Filters = request.Rule.SinkFilters
	if role == rule.EndpointSource {
		base.Filters = request.Rule.SourceFilters
	}
	if request.Scope.Language != "" && !languageAllowed(request.Scope.Language, request.Rule.Languages, request.Scope.Language) {
		return nil, nil
	}
	discovery := role == rule.EndpointSink && request.Rule.GetMode() == rule.ModeCF && len(request.Rule.Sources) == 0
	if discovery || pattern || request.Scope.Language != "" || len(request.Rule.Languages) == 0 {
		return []endpoint.Request{base}, nil
	}
	var queries []endpoint.Request
	for _, language := range request.Rule.Languages {
		query := base
		query.Scope.Language = language
		queries = append(queries, query)
	}
	return queries, nil
}

// languageAllowed combines the Rule implementation language and singular native scope constraint.
func languageAllowed(language string, allowed []string, scopeLanguage string) bool {
	if scopeLanguage != "" && !strings.EqualFold(language, scopeLanguage) {
		return false
	}
	if len(allowed) == 0 {
		return true
	}
	for _, candidate := range allowed {
		if strings.EqualFold(language, candidate) {
			return true
		}
	}
	return false
}

// markIncomplete retains a placeholder when bounded selection produced no usable identity.
func markIncomplete(contexts []pathmatch.Endpoint, incomplete bool) []pathmatch.Endpoint {
	if !incomplete {
		return contexts
	}
	if len(contexts) == 0 {
		return []pathmatch.Endpoint{{Incomplete: true}}
	}
	for index := range contexts {
		contexts[index].Incomplete = true
	}
	return contexts
}
