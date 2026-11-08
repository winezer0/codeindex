package entrypoint

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

const (
	defaultLimit           = 1000
	invalidSource          = "rule entrypoint: catalog source is required"
	invalidContext         = "rule entrypoint: context is required"
	invalidSelector        = "rule entrypoint: external selector is required"
	incompleteMessage      = "rule entrypoint: catalog resolution is incomplete"
	entryIdentitySeparator = "\x00"
)

// ErrIncompleteResolution distinguishes bounded evidence from complete absence.
var ErrIncompleteResolution = errors.New(incompleteMessage)

// IncompleteResolutionError retains partial native evidence across finding-only application boundaries.
type IncompleteResolutionError struct {
	Result Result
	Cause  error
}

// Error describes incomplete resolution with its original backend cause.
func (err *IncompleteResolutionError) Error() string { return err.Unwrap().Error() }

// Unwrap preserves the incomplete sentinel and original backend classification.
func (err *IncompleteResolutionError) Unwrap() error {
	return errors.Join(ErrIncompleteResolution, err.Cause)
}

// Request bounds one external-source selection within the caller's active read pass.
type Request struct {
	Selector  string
	Scope     toolscontract.CatalogScope
	Languages []string
	Limit     int
}

// Entry keeps the external source distinct from its implementation symbol.
type Entry struct {
	Source  toolscontract.NodeInfo
	Handler toolscontract.NodeInfo
	Prefix  []toolscontract.EdgeInfo
}

// Result retains every bounded native read used to derive entries, including failed partial reads.
type Result struct {
	Entries    []Entry
	Catalog    toolscontract.NodeCatalogResult
	Relations  toolscontract.EdgeCatalogResult
	Handlers   toolscontract.NodeBatchResult
	Incomplete bool
}

// Resolve joins persisted external-source relations and handler nodes without graph traversal.
func Resolve(ctx context.Context, source toolscontract.CatalogService, request Request) (Result, error) {
	if ctx == nil {
		return Result{}, errors.New(invalidContext)
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if source == nil {
		return Result{}, errors.New(invalidSource)
	}
	if !IsSelector(request.Selector) {
		return Result{}, errors.New(invalidSelector)
	}
	if request.Limit <= 0 {
		request.Limit = defaultLimit
	}
	request.Limit = min(request.Limit, toolscontract.MaxCatalogLimit)
	var result Result
	var err error
	result.Catalog, err = source.QueryNodes(ctx, CompileCatalogRequest(request))
	if err == nil && result.Catalog.SnapshotIdentity == "" {
		err = toolscontract.ErrRevisionMismatch
	}
	result.Incomplete = result.Catalog.Truncated || err != nil
	if err != nil {
		return finish(result, err)
	}
	selected := selectedSources(result.Catalog.Nodes, request.Selector)
	if len(selected) == 0 {
		return finish(result, nil)
	}
	edges, err := source.QueryEdges(ctx, relationRequest(request, result.Catalog.SnapshotIdentity, selected))
	if snapshotChanged(result.Catalog.SnapshotIdentity, edges.SnapshotIdentity) {
		result.Incomplete = true
		return finish(result, errors.Join(err, toolscontract.ErrRevisionMismatch))
	}
	result.Relations = edges
	result.Incomplete = result.Incomplete || edges.Truncated || err != nil
	if err != nil {
		return finish(result, err)
	}
	ids := handlerIDs(selected, edges.Edges)
	if len(ids) == 0 {
		return finish(result, nil)
	}
	handlers, err := source.GetNodes(ctx, toolscontract.NodeBatchRequest{IDs: ids, ExpectedSnapshotIdentity: result.Catalog.SnapshotIdentity,
		Scope: toolscontract.ScopeFilter{WorkspaceID: request.Scope.WorkspaceID, RepoPrefix: request.Scope.RepoPrefix, ProjectID: request.Scope.ProjectID, ScopeID: request.Scope.ScopeID}})
	if snapshotChanged(result.Catalog.SnapshotIdentity, handlers.SnapshotIdentity) {
		result.Incomplete = true
		return finish(result, errors.Join(err, toolscontract.ErrRevisionMismatch))
	}
	result.Handlers = handlers
	result.Incomplete = result.Incomplete || len(handlers.MissingIDs) > 0 || err != nil
	result.Entries = bindEntries(selected, edges.Edges, handlers.Nodes, request.Languages)
	return finish(result, err)
}

// selectedSources excludes diagnostic near matches from external endpoint identity.
func selectedSources(nodes []toolscontract.NodeInfo, selector string) map[string]toolscontract.NodeInfo {
	result := make(map[string]toolscontract.NodeInfo)
	for _, node := range nodes {
		if node.ID != "" && MatchesSelector(node, selector) {
			result[node.ID] = node
		}
	}
	return result
}

// relationRequest batches the bounded source inventory into one native incident-relation read.
func relationRequest(request Request, snapshot string, sources map[string]toolscontract.NodeInfo) toolscontract.EdgeCatalogRequest {
	var ids []string
	var kinds []basetypes.EdgeKind
	for id, node := range sources {
		ids = append(ids, id)
		for _, kind := range RelationKinds(node) {
			if !slices.Contains(kinds, kind) {
				kinds = append(kinds, kind)
			}
		}
	}
	slices.Sort(ids)
	slices.Sort(kinds)
	return toolscontract.EdgeCatalogRequest{CatalogScope: request.Scope, CatalogPage: toolscontract.CatalogPage{Limit: request.Limit, ExpectedSnapshotIdentity: snapshot}, ToIDs: ids, Kinds: kinds}
}

// handlerIDs admits only native relations with the external source in the persisted target role.
func handlerIDs(sources map[string]toolscontract.NodeInfo, edges []toolscontract.EdgeInfo) []string {
	var ids []string
	for _, edge := range edges {
		source, ok := sources[edge.To]
		if ok && edge.From != "" && slices.Contains(RelationKinds(source), edge.Kind) && !slices.Contains(ids, edge.From) {
			ids = append(ids, edge.From)
		}
	}
	return ids
}

// bindEntries creates transient reverse prefixes while keeping original persisted relations intact.
func bindEntries(sources map[string]toolscontract.NodeInfo, edges []toolscontract.EdgeInfo, nodes []toolscontract.NodeInfo, languages []string) []Entry {
	handlers := make(map[string]toolscontract.NodeInfo)
	for _, node := range nodes {
		if languageAllowed(node.Language, languages) {
			handlers[node.ID] = node
		}
	}
	var entries []Entry
	seen := make(map[string]bool)
	for _, edge := range edges {
		source, ok := sources[edge.To]
		handler, found := handlers[edge.From]
		key := edge.To + entryIdentitySeparator + edge.From
		if !ok || !found || seen[key] || !slices.Contains(RelationKinds(source), edge.Kind) {
			continue
		}
		seen[key] = true
		prefix := []toolscontract.EdgeInfo{toolscontract.CloneEdgeInfo(edge)}
		prefix[0].From, prefix[0].To = edge.To, edge.From
		prefix[0].TraversalDirection = toolscontract.FlowDirectionReverse
		entries = append(entries, Entry{Source: source, Handler: handler, Prefix: prefix})
	}
	return entries
}

// languageAllowed applies Rule implementation language constraints after joining external contracts.
func languageAllowed(language string, allowed []string) bool {
	if len(allowed) == 0 {
		return true
	}
	for _, candidate := range allowed {
		if strings.EqualFold(candidate, language) {
			return true
		}
	}
	return false
}

// snapshotChanged rejects cross-snapshot evidence before it enters a joined result.
func snapshotChanged(expected, actual string) bool { return expected != "" && expected != actual }

// finish keeps uncertainty explicit while preserving original backend causes.
func finish(result Result, err error) (Result, error) {
	if result.Incomplete {
		return result, &IncompleteResolutionError{Result: result, Cause: err}
	}
	return result, err
}
