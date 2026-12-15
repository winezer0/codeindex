package graphmatch

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/ruleengine/pathmatch"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

type preparationSource struct {
	Source
	symbols  []toolscontract.ResolveSymbolCandidatesRequest
	catalog  []toolscontract.NodeCatalogRequest
	contexts []toolscontract.GraphContextRequest
	resolve  func(toolscontract.ResolveSymbolCandidatesRequest) (toolscontract.ResolveSymbolCandidatesResult, error)
	nodes    func(toolscontract.NodeCatalogRequest) (toolscontract.NodeCatalogResult, error)
	graph    func(toolscontract.GraphContextRequest) (toolscontract.GraphContextResult, error)
}

// SnapshotIdentity returns the fixed identity borrowed by the preparation stub.
func (source *preparationSource) SnapshotIdentity(context.Context) (string, error) {
	return "snapshot", nil
}

type identityFailureSource struct {
	preparationSource
	identity string
	err      error
}

// SnapshotIdentity exposes the actual owner failure without opening another read context.
func (source *identityFailureSource) SnapshotIdentity(context.Context) (string, error) {
	return source.identity, source.err
}

// TestPrepareSnapshotFailure refuses to prepare unversioned graph identities.
func TestPrepareSnapshotFailure(t *testing.T) {
	failure := errors.New("snapshot unavailable")
	for _, cause := range []error{failure, nil} {
		source := &identityFailureSource{err: cause}
		result, err := Prepare(t.Context(), source, Request{Rule: &rule.Rule{Locate: rule.LocateNode, Mode: rule.ModeCF, Sinks: []string{"Sink"}}})
		want := cause
		if want == nil {
			want = toolscontract.ErrRevisionMismatch
		}
		if !errors.Is(err, want) || !result.Incomplete || len(source.catalog) != 0 || len(source.symbols) != 0 {
			t.Fatalf("result=%#v error=%v", result, err)
		}
	}
	if got := (&PreparationError{}).Error(); got != incompletePreparationMessage {
		t.Fatalf("empty error=%s", got)
	}
}

// ResolveSymbolCandidates records the complete native identity request.
func (source *preparationSource) ResolveSymbolCandidates(_ context.Context, request toolscontract.ResolveSymbolCandidatesRequest) (toolscontract.ResolveSymbolCandidatesResult, error) {
	source.symbols = append(source.symbols, request)
	if source.resolve != nil {
		return source.resolve(request)
	}
	return toolscontract.ResolveSymbolCandidatesResult{ResolutionState: toolscontract.SymbolResolutionStateNoMatch}, nil
}

// QueryNodes records pattern bounds without creating another graph service.
func (source *preparationSource) QueryNodes(_ context.Context, request toolscontract.NodeCatalogRequest) (toolscontract.NodeCatalogResult, error) {
	source.catalog = append(source.catalog, request)
	if source.nodes != nil {
		return source.nodes(request)
	}
	return toolscontract.NodeCatalogResult{CatalogPageResult: toolscontract.CatalogPageResult{SnapshotIdentity: "snapshot"}}, nil
}

// GetNodes restores selected catalog fixtures under their requested snapshot.
func (source *preparationSource) GetNodes(_ context.Context, request toolscontract.NodeBatchRequest) (toolscontract.NodeBatchResult, error) {
	result := toolscontract.NodeBatchResult{SnapshotIdentity: request.ExpectedSnapshotIdentity}
	byID := make(map[string]toolscontract.NodeInfo)
	for _, page := range source.catalog {
		nodes, err := source.nodes(page)
		if err != nil {
			return result, err
		}
		for _, node := range nodes.Nodes {
			byID[node.ID] = node
		}
	}
	for _, id := range request.IDs {
		if node, ok := byID[id]; ok {
			result.Nodes = append(result.Nodes, node)
		}
	}
	return result, nil
}

// QueryGraphContext records slot/discovery options and delegates only the requested read.
func (source *preparationSource) QueryGraphContext(_ context.Context, request toolscontract.GraphContextRequest) (toolscontract.GraphContextResult, error) {
	source.contexts = append(source.contexts, request)
	if source.graph != nil {
		return source.graph(request)
	}
	return toolscontract.GraphContextResult{}, nil
}

// exactResolution produces explicit identity evidence for a single stored node.
func exactResolution(node toolscontract.NodeInfo) toolscontract.ResolveSymbolCandidatesResult {
	return toolscontract.ResolveSymbolCandidatesResult{ResolutionState: toolscontract.SymbolResolutionStateExact, Candidates: []toolscontract.SymbolCandidate{{Node: node, ExactMatch: true, QualifiedIdentity: true}}}
}

// endpointIDs compares actual identities, retaining unresolved placeholders explicitly.
func endpointIDs(endpoints []pathmatch.Endpoint) []string {
	ids := make([]string, 0, len(endpoints))
	for _, endpoint := range endpoints {
		ids = append(ids, endpoint.ID)
	}
	return ids
}

// TestPrepareValidation rejects invalid boundaries before querying the source.
func TestPrepareValidation(t *testing.T) {
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	valid := &rule.Rule{Locate: rule.LocateNode, Mode: rule.ModeCF, Sinks: []string{"Sink"}}
	for _, test := range []struct {
		name    string
		ctx     context.Context
		source  Source
		current *rule.Rule
		message string
	}{
		{"context", nil, &preparationSource{}, valid, contextRequired},
		{"canceled", canceled, &preparationSource{}, valid, context.Canceled.Error()},
		{"source", t.Context(), nil, valid, sourceRequired},
		{"rule", t.Context(), &preparationSource{}, nil, ruleRequired},
		{"mode", t.Context(), &preparationSource{}, &rule.Rule{Mode: rule.ModeNone}, unsupportedRule},
		{"locate", t.Context(), &preparationSource{}, &rule.Rule{Mode: rule.ModeCF, Locate: rule.LocateCode}, unsupportedRule},
		{"endpoints", t.Context(), &preparationSource{}, &rule.Rule{Locate: rule.LocateNode, Mode: rule.ModeTF}, endpointsRequired},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := Prepare(test.ctx, test.source, Request{Rule: test.current})
			if err == nil || err.Error() != test.message {
				t.Fatalf("error=%v; want=%s", err, test.message)
			}
		})
	}
}

// TestPrepareSelection preserves scope, diagnostics and selection loss independently of admitted IDs.
func TestPrepareSelection(t *testing.T) {
	goNode := toolscontract.NodeInfo{ID: "go", Name: "Read", QualName: "app.Read", Kind: basetypes.KindFunction, Package: "app", Language: basetypes.LanguageGo}
	pyNode := goNode
	pyNode.ID, pyNode.Language = "python", basetypes.LanguagePython
	for _, test := range []struct {
		name       string
		selector   string
		languages  []string
		scope      toolscontract.ScopeFilter
		filters    *rule.EndpointFilters
		resolution toolscontract.ResolveSymbolCandidatesResult
		ids        []string
		calls      int
		incomplete bool
	}{
		{name: "literal", selector: "Read", resolution: exactResolution(goNode), ids: []string{"go"}, calls: 1},
		{name: "languages", selector: "Read", languages: []string{basetypes.LanguageGo, basetypes.LanguagePython}, resolution: toolscontract.ResolveSymbolCandidatesResult{ResolutionState: toolscontract.SymbolResolutionStateConstrainedCandidates, Candidates: []toolscontract.SymbolCandidate{{Node: goNode, IdentityConstrained: true}, {Node: pyNode, IdentityConstrained: true}}}, ids: []string{"go", "python"}, calls: 2},
		{name: "scope", selector: "Read", languages: []string{basetypes.LanguageGo, basetypes.LanguagePython}, scope: toolscontract.ScopeFilter{Language: basetypes.LanguageGo, Package: "app", WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "project", ScopeID: "scope"}, resolution: exactResolution(goNode), ids: []string{"go"}, calls: 1},
		{name: "contradictory_scope", selector: "Read", languages: []string{basetypes.LanguagePython}, scope: toolscontract.ScopeFilter{Language: basetypes.LanguageGo}, ids: []string{}, calls: 0},
		{name: "kind_filter", selector: "Read", resolution: exactResolution(goNode), filters: &rule.EndpointFilters{Kinds: []string{string(basetypes.KindMethod)}}, ids: []string{}, calls: 1},
		{name: "package_filter", selector: "Read", resolution: exactResolution(goNode), filters: &rule.EndpointFilters{Packages: []string{" APP "}}, ids: []string{"go"}, calls: 1},
		{name: "diagnostic", selector: "Read", resolution: toolscontract.ResolveSymbolCandidatesResult{ResolutionState: toolscontract.SymbolResolutionStateAmbiguous, Candidates: []toolscontract.SymbolCandidate{{Node: goNode}, {Node: pyNode}}}, ids: []string{""}, calls: 1, incomplete: true},
		{name: "bounded_identity", selector: "Read", resolution: toolscontract.ResolveSymbolCandidatesResult{ResolutionState: toolscontract.SymbolResolutionStateIncomplete, Truncated: true, Candidates: []toolscontract.SymbolCandidate{{Node: goNode, IdentityConstrained: true}}}, ids: []string{"go"}, calls: 1, incomplete: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := &preparationSource{resolve: func(toolscontract.ResolveSymbolCandidatesRequest) (toolscontract.ResolveSymbolCandidatesResult, error) {
				return test.resolution, nil
			}}
			result, err := Prepare(t.Context(), source, Request{Rule: &rule.Rule{Locate: rule.LocateNode, Mode: rule.ModeCF, Sources: []string{test.selector}, Languages: test.languages, SourceFilters: test.filters}, Scope: test.scope, EndpointLimit: 7})
			if err != nil || !reflect.DeepEqual(endpointIDs(result.Sources), test.ids) || result.Incomplete != test.incomplete || len(source.symbols) != test.calls {
				t.Fatalf("ids=%v incomplete=%v calls=%d error=%v", endpointIDs(result.Sources), result.Incomplete, len(source.symbols), err)
			}
			for _, query := range source.symbols {
				if query.Limit != 7 || query.Scope.Package != test.scope.Package || query.Scope.WorkspaceID != test.scope.WorkspaceID || query.Scope.ScopeID != test.scope.ScopeID || query.Scope.RepoPrefix != test.scope.RepoPrefix || query.Scope.ProjectID != test.scope.ProjectID {
					t.Fatalf("request=%#v", query)
				}
			}
			for _, candidate := range result.Sources {
				if candidate.Incomplete != test.incomplete {
					t.Fatalf("endpoint incomplete=%v", candidate.Incomplete)
				}
			}
		})
	}
}

// TestPreparePattern enumerates a combined language catalog once and retains native selection evidence.
func TestPreparePattern(t *testing.T) {
	source := &preparationSource{nodes: func(toolscontract.NodeCatalogRequest) (toolscontract.NodeCatalogResult, error) {
		return toolscontract.NodeCatalogResult{CatalogPageResult: toolscontract.CatalogPageResult{SnapshotIdentity: "snapshot"}, Nodes: []toolscontract.NodeInfo{{ID: "read", Name: "Read", Kind: basetypes.KindFunction, Language: basetypes.LanguageGo}, {ID: "python", Name: "Read", Kind: basetypes.KindFunction, Language: basetypes.LanguagePython}}}, nil
	}}
	result, err := Prepare(t.Context(), source, Request{Rule: &rule.Rule{Locate: rule.LocateNode, Mode: rule.ModeCF, Sinks: []string{"*Read*"}, Languages: []string{basetypes.LanguageGo}}, Scope: toolscontract.ScopeFilter{Package: "app"}})
	if err != nil || !reflect.DeepEqual(endpointIDs(result.Sinks), []string{"read"}) || len(source.catalog) != 1 || len(source.symbols) != 0 || len(result.Symbols) != 1 {
		t.Fatalf("ids=%v catalogs=%d symbols=%d error=%v", endpointIDs(result.Sinks), len(source.catalog), len(source.symbols), err)
	}
	if !reflect.DeepEqual(source.catalog[0].Languages, []string{basetypes.LanguageGo}) || !reflect.DeepEqual(source.catalog[0].Packages, []string{"app"}) || result.Symbols[0].Role != rule.EndpointSink {
		t.Fatalf("catalog=%#v role=%s", source.catalog[0], result.Symbols[0].Role)
	}
}

// TestPreparePartialFailures retains earlier and same-operation evidence with the original failure.
func TestPreparePartialFailures(t *testing.T) {
	failure := errors.New("query failed")
	for _, selector := range []string{"Source", "Sink"} {
		t.Run(selector, func(t *testing.T) {
			source := &preparationSource{resolve: func(query toolscontract.ResolveSymbolCandidatesRequest) (toolscontract.ResolveSymbolCandidatesResult, error) {
				result := exactResolution(toolscontract.NodeInfo{ID: query.Query, Language: basetypes.LanguageGo})
				if query.Query == selector {
					return result, failure
				}
				return result, nil
			}}
			result, err := Prepare(t.Context(), source, Request{Rule: &rule.Rule{Locate: rule.LocateNode, Mode: rule.ModeCF, Sources: []string{"Source"}, Sinks: []string{"Sink"}}})
			var partial *PreparationError
			if !errors.As(err, &partial) || !errors.Is(err, failure) || !result.Incomplete || !reflect.DeepEqual(partial.Result, result) || err.Error() != failure.Error() || !reflect.DeepEqual(endpointIDs(result.Sources), []string{"Source"}) {
				t.Fatalf("source IDs=%v incomplete=%v error=%v", endpointIDs(result.Sources), result.Incomplete, err)
			}
		})
	}
	_, err := Prepare(t.Context(), &preparationSource{}, Request{Rule: &rule.Rule{Locate: rule.LocateNode, Mode: rule.ModeCF, Sinks: []string{"["}}})
	if err == nil {
		t.Fatal("invalid selector accepted")
	}
}
