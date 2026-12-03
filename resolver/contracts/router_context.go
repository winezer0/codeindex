package contracts

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery/importbinding"
	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/graphrelations"
	"github.com/winezer0/parser/modelutils/graphcopy"
)

const maxRouterContextDepth = 16

type routerContextKey struct {
	workspace string
	project   string
	repo      string
	language  string
	framework string
	file      string
	scope     string
	symbol    string
}
type routerRelation struct {
	parent       routerContextKey
	prefix       string
	kind         string
	state        string
	participants []basetypes.RouteParticipant
}

type routerContextInputs struct {
	nodes    []*basetypes.Node
	bindings []graph_store.ImportBinding
	paths    []string
}

// prepareRouterContextInputs captures file paths with router facts without retaining a reader.
func prepareRouterContextInputs(ctx context.Context, graph graph_store.ContextGraphWriter, opts Options) (routerContextInputs, error) {
	var inputs routerContextInputs
	err := graph_store.WithContextFactSession(ctx, graph, func(reader graph_store.ContextFactReader) error {
		var err error
		inputs.nodes, err = graph_store.ReadAllNodesStrict(ctx, reader)
		if err != nil {
			return err
		}
		if snapshot, ok := reader.(importbinding.SnapshotReader); ok {
			inputs.bindings, err = importbinding.ListAllInObservedScopes(ctx, snapshot)
			if err != nil {
				return err
			}
		}
		if opts.ReadSourceForPath != nil {
			inputs.paths = scanFilePathsFromNodes(inputs.nodes, opts.RepoPrefix)
		}
		return nil
	})
	return inputs, err
}

func scanFilePathsFromNodes(nodes []*basetypes.Node, repoPrefix string) []string {
	if repoPrefix != "" {
		query := graph_store.NodeQuery{RepoPrefixes: []string{repoPrefix}}
		contracts := make([]*basetypes.Node, 0)
		for _, node := range nodes {
			if node != nil && node.Kind == basetypes.KindContract && graph_store.NodeMatchesQuery(node, query) {
				contracts = append(contracts, node)
			}
		}
		sort.SliceStable(contracts, func(i, j int) bool {
			return graph_store.NodeQueryLessFor(query, contracts[i], contracts[j])
		})
		nodes = contracts
	}
	seen := make(map[string]struct{})
	var paths []string
	for _, node := range nodes {
		if node == nil || node.Kind != basetypes.KindContract || node.FilePath == "" {
			continue
		}
		if _, exists := seen[node.FilePath]; exists {
			continue
		}
		seen[node.FilePath] = struct{}{}
		paths = append(paths, node.FilePath)
	}
	return paths
}

// resolveRouterContexts applies router metadata and returns the unchanged contract file paths.
func resolveRouterContexts(ctx context.Context, graph graph_store.ContextGraphWriter, registry *contractmodel.Registry, opts Options) ([]string, error) {
	revision, err := graph.ProjectionRevisionContext(ctx)
	if err != nil {
		return nil, err
	}
	inputs, err := prepareRouterContextInputs(ctx, graph, opts)
	if err != nil {
		return nil, err
	}
	nodes := inputs.nodes
	relations := collectRouterRelations(nodes, opts.RepoPrefix, inputs.bindings)
	var staged []*basetypes.Node
	for _, contract := range registry.All() {
		if contract.Role != contractmodel.RoleProvider || contract.Type != contractmodel.ContractHTTP || contract.Meta == nil {
			continue
		}
		router, _ := contract.Meta[basetypes.MetaRouterSymbol].(string)
		scope, _ := contract.Meta[basetypes.MetaRouterScopeID].(string)
		framework, _ := contract.Meta[basetypes.MetaFramework].(string)
		key := routerContextKey{workspace: contract.WorkspaceID, project: contract.ProjectID, repo: contract.RepoPrefix, language: contract.Language, framework: framework, file: contract.FilePath, scope: scope, symbol: router}
		if (router == "" || scope == "") && len(relations[globalRouterContextKey(key)]) == 0 && contract.Meta[basetypes.MetaRouterSourceMetadata] == nil {
			continue
		}
		prefix, diagnostics, participants := resolveRouterEvidence(key, relations)
		contract.Meta = cloneContractMeta(contract.Meta)
		restoreRouterSourceMetadata(contract.Meta)
		local, _ := basetypes.DecodeRouteParticipants(contract.Meta[basetypes.MetaRouteParticipants])
		local = localRouteParticipants(local)
		delete(contract.Meta, basetypes.MetaRouteParticipants)
		if len(local) > 0 {
			contract.Meta[basetypes.MetaRouteParticipants] = local
		}
		if contract.Meta[basetypes.MetaRouteParticipantState] == basetypes.RouteParticipantStateConflict {
			alternatives := basetypes.DecodeRouteParticipantAlternatives(contract.Meta[basetypes.MetaRouteParticipantAlternatives])
			for index := range alternatives {
				alternatives[index] = append(append([]basetypes.RouteParticipant(nil), participants...), localRouteParticipants(alternatives[index])...)
			}
			contract.Meta[basetypes.MetaRouteParticipantAlternatives] = alternatives
		} else if len(participants) > 0 {
			contract.Meta[basetypes.MetaRouteParticipants] = append(participants, local...)
			if contract.Meta[basetypes.MetaRouteParticipantState] != basetypes.RouteParticipantStateConflict {
				contract.Meta[basetypes.MetaRouteParticipantState] = basetypes.RouteParticipantStatePartial
			}
		}
		updated := applyRouterContext(registry, contract, prefix, diagnostics)
		staged = append(staged, projectRouterContext(nodes, updated)...)
	}
	if len(staged) == 0 {
		return inputs.paths, nil
	}
	edges, err := projectRouterDispatchEdges(ctx, graph, staged)
	if err != nil {
		return nil, err
	}
	writer, ok := graph.(graph_store.ContextGraphRewriter)
	if !ok {
		return nil, graph_store.ErrGraphRewriteUnavailable
	}
	// Router projection changes metadata only; node kind, repository and file path stay unchanged.
	return inputs.paths, writer.ApplyGraphRewriteContext(ctx, graph_store.GraphRewrite{ExpectedRevision: revision, Nodes: staged, Edges: graph_store.EdgeMutationFromReindexes(edges)})
}

// projectRouterDispatchEdges refreshes existing framework bindings without changing their endpoints.
func projectRouterDispatchEdges(ctx context.Context, graph graph_store.ContextGraphWriter, nodes []*basetypes.Node) ([]graph_store.EdgeReindex, error) {
	ids := make([]string, 0, len(nodes))
	dispatches := make(map[string]string)
	for _, node := range nodes {
		ids = append(ids, node.ID)
		dispatches[node.ID], _ = node.Meta[basetypes.MetaContractID].(string)
	}
	incoming, err := graph_store.ReadInEdgesByNodeIDsStrict(ctx, graph, ids)
	if err != nil {
		return nil, err
	}
	var result []graph_store.EdgeReindex
	for _, edges := range incoming {
		for _, edge := range edges {
			if edge.Kind != basetypes.EdgeProvides || edge.Meta[basetypes.MetaFrameworkBindingKind] == nil {
				continue
			}
			copy := graphcopy.CloneEdge(edge)
			copy.Meta[basetypes.MetaFrameworkDispatchID] = dispatches[edge.To]
			key := basetypes.EdgeKeyOf(edge)
			result = append(result, graph_store.EdgeReindex{Edge: copy, OldKey: &key})
		}
	}
	return result, nil
}

// collectRouterRelations indexes scoped group, mount, and with relationships.
func collectRouterRelations(nodes []*basetypes.Node, repoPrefix string, bindings []graph_store.ImportBinding) map[routerContextKey][]routerRelation {
	relations := make(map[routerContextKey][]routerRelation)
	exports := collectRouterExports(nodes, repoPrefix)
	for _, node := range nodes {
		if node == nil || node.Meta == nil || (repoPrefix != "" && node.RepoPrefix != repoPrefix) {
			continue
		}
		if node.Meta[basetypes.MetaEventKind] != basetypes.EventKindRouterFact {
			continue
		}
		operation, _ := node.Meta[basetypes.MetaRouterOperation].(string)
		if operation != basetypes.RouterOperationGroup && operation != basetypes.RouterOperationMount && operation != basetypes.RouterOperationWith && operation != basetypes.RouterOperationUse && operation != basetypes.RouterOperationGlobal {
			continue
		}
		child, _ := node.Meta[basetypes.MetaRouterSymbol].(string)
		parent, _ := node.Meta[basetypes.MetaRouterParent].(string)
		scope, _ := node.Meta[basetypes.MetaRouterScopeID].(string)
		prefix, _ := node.Meta[basetypes.MetaPath].(string)
		state, _ := node.Meta[basetypes.MetaRouterResolutionState].(string)
		if operation != basetypes.RouterOperationGlobal && (child == "" || parent == "" && operation != basetypes.RouterOperationUse || scope == "") {
			continue
		}
		key := routerFactContextKey(node, scope, child)
		if operation == basetypes.RouterOperationGlobal {
			key = globalRouterContextKey(key)
		}
		relation := routerRelation{parent: routerFactContextKey(node, scope, parent), prefix: prefix, kind: operation, state: state}
		relation.participants, _ = basetypes.DecodeRouteParticipants(node.Meta[basetypes.MetaRouteParticipants])
		for index := range relation.participants {
			relation.participants[index].SourceFile = node.FilePath
			relation.participants[index].Registration = operation
			relation.participants[index].RegistrationLine = node.StartLine
			relation.participants[index].ScopeRouter = child
		}
		if operation == basetypes.RouterOperationMount {
			if relation.state != basetypes.RouterResolutionDynamic {
				relation.state = basetypes.RouterResolutionCandidate
			}
			target, retained := routerMountTarget(routerMountInput{node: node, child: child, nodes: nodes, bindings: bindings, exports: exports}, key)
			if !retained {
				continue
			}
			key = target
		}
		relations[key] = append(relations[key], relation)
	}
	for key := range relations {
		sortRouterRelations(relations[key])
	}
	return relations
}

// collectRouterExports indexes exported router factories and their returned local routers.
func collectRouterExports(nodes []*basetypes.Node, repoPrefix string) map[string][]routerContextKey {
	exports := make(map[string][]routerContextKey)
	for _, node := range nodes {
		if node == nil || node.Meta == nil || (repoPrefix != "" && node.RepoPrefix != repoPrefix) {
			continue
		}
		if node.Meta[basetypes.MetaEventKind] != basetypes.EventKindRouterFact || node.Meta[basetypes.MetaRouterOperation] != basetypes.RouterOperationExport {
			continue
		}
		name, _ := node.Meta[basetypes.MetaRouterSymbol].(string)
		local, _ := node.Meta[basetypes.MetaRouterParent].(string)
		scope, _ := node.Meta[basetypes.MetaRouterScopeID].(string)
		if name != "" && local != "" && scope != "" {
			exports[name] = append(exports[name], routerFactContextKey(node, scope, local))
		}
	}
	return exports
}

// routerFactContextKey isolates composition facts by persisted project and lexical owner.
func routerFactContextKey(node *basetypes.Node, owner, symbol string) routerContextKey {
	framework, _ := node.Meta[basetypes.MetaFramework].(string)
	return routerContextKey{workspace: node.WorkspaceID, project: node.ProjectID, repo: node.RepoPrefix, language: node.Language, framework: framework, file: node.FilePath, scope: owner, symbol: symbol}
}

// sameRouterBoundary prevents name fallback from crossing projects, languages or frameworks.
func sameRouterBoundary(left, right routerContextKey) bool {
	return left.workspace == right.workspace && left.project == right.project && left.repo == right.repo && left.language == right.language && left.framework == right.framework
}

// routerExportsInBoundary excludes identically named exports in other projects.
func routerExportsInBoundary(values []routerContextKey, key routerContextKey) []routerContextKey {
	var result []routerContextKey
	for _, value := range values {
		value = routerExportFramework(value, key)
		if sameRouterBoundary(value, key) {
			result = append(result, value)
		}
	}
	return result
}

// routerExportFramework specializes framework-neutral returned-router facts to a candidate mount.
func routerExportFramework(exported, mount routerContextKey) routerContextKey {
	if exported.framework == "" {
		exported.framework = mount.framework
	}
	return exported
}

// resolveRouterPrefix follows one bounded parent chain and returns diagnostic reasons.
func resolveRouterPrefix(start routerContextKey, relations map[routerContextKey][]routerRelation) (string, []string) {
	prefix, diagnostics, _ := resolveRouterEvidence(start, relations)
	return prefix, diagnostics
}

// resolveRouterEvidence follows the existing bounded traversal and retains registration evidence.
func resolveRouterEvidence(start routerContextKey, relations map[routerContextKey][]routerRelation) (string, []string, []basetypes.RouteParticipant) {
	walk := routerEvidenceWalk{relations: relations, prefixKnown: true, seen: make(map[basetypes.RouteParticipant]bool)}
	if global := relations[globalRouterContextKey(start)]; len(global) > 0 {
		walk.registrations(global)
		walk.diagnostic(basetypes.RouterDiagnosticGlobalScopeUnknown)
	}
	walk.visit(start, 0, nil)
	return joinRouterPathParts(walk.parts), walk.diagnostics, walk.participants
}

// globalRouterContextKey retains the project boundary while making deployment scope explicitly unknown.
func globalRouterContextKey(key routerContextKey) routerContextKey {
	key.file, key.scope, key.symbol = "", "", ""
	return key
}

// routerRelationsForKey uses exact owners and retains unbound mounts only as candidates.
func routerRelationsForKey(key routerContextKey, relations map[routerContextKey][]routerRelation) []routerRelation {
	if exact := relations[key]; len(exact) > 0 {
		return exact
	}
	qualified := key.symbol
	if index := strings.LastIndexByte(qualified, '.'); index >= 0 {
		qualified = qualified[index+1:]
	}
	var crossFile []routerRelation
	for candidate, values := range relations {
		if !sameRouterBoundary(candidate, key) || candidate.file == key.file {
			continue
		}
		if candidate.symbol == qualified || strings.HasSuffix(candidate.symbol, "."+qualified) {
			crossFile = append(crossFile, candidateMountRelations(values)...)
		}
	}
	sortRouterRelations(crossFile)
	return crossFile
}

// candidateMountRelations prevents same-name global registrations from crossing file boundaries.
func candidateMountRelations(values []routerRelation) []routerRelation {
	var result []routerRelation
	for _, value := range values {
		if value.kind != basetypes.RouterOperationMount {
			continue
		}
		if value.state != basetypes.RouterResolutionDynamic {
			value.state = basetypes.RouterResolutionCandidate
		}
		result = append(result, value)
	}
	return result
}

// sortRouterRelations stabilizes source evidence independently of storage iteration order.
func sortRouterRelations(values []routerRelation) {
	sort.SliceStable(values, func(i, j int) bool {
		left, right := values[i], values[j]
		if len(left.participants) > 0 && len(right.participants) > 0 {
			first, second := left.participants[0], right.participants[0]
			if first.SourceFile != second.SourceFile {
				return first.SourceFile < second.SourceFile
			}
			if first.Line != second.Line {
				return first.Line < second.Line
			}
			if first.Column != second.Column {
				return first.Column < second.Column
			}
		}
		return fmt.Sprint(left.parent, left.kind, left.prefix) < fmt.Sprint(right.parent, right.kind, right.prefix)
	})
}

// applyRouterContext updates a contract path and preserves resolver diagnostics.
func applyRouterContext(registry *contractmodel.Registry, contract contractmodel.Contract, prefix string, diagnostics []string) contractmodel.Contract {
	originalID := contract.ID
	contract.Meta = cloneContractMeta(contract.Meta)
	applyRouterDiagnostics(contract.Meta, diagnostics)
	path, _ := contract.Meta[basetypes.MetaPath].(string)
	if raw, ok := contract.Meta[basetypes.MetaRouterRawPath].(string); ok && raw != "" {
		path, _ = graphrelations.NormalizeRoutePath(raw)
	} else {
		contract.Meta[basetypes.MetaRouterRawPath] = path
	}
	if path != "" {
		path = joinRouterPaths(prefix, path)
		method, _ := contract.Meta[basetypes.MetaMethod].(string)
		contract.ID, path, _ = contractmodel.MakeHTTPContractID(method, path)
		contract.Meta[basetypes.MetaPath] = path
		contract.Meta[basetypes.MetaContractID] = contract.ID
	}
	registry.ReplaceInstance(originalID, contract)
	return contract
}

// localRouteParticipants removes previously derived composition facts before recomputation.
func localRouteParticipants(input []basetypes.RouteParticipant) []basetypes.RouteParticipant {
	var result []basetypes.RouteParticipant
	for _, participant := range input {
		if participant.Registration == "" {
			result = append(result, participant)
		}
	}
	return result
}

// projectRouterContext updates stable registration instances and their parser event projection.
func projectRouterContext(nodes []*basetypes.Node, contract contractmodel.Contract) []*basetypes.Node {
	if contract.NodeID == "" {
		return nil
	}
	var result []*basetypes.Node
	for _, node := range nodes {
		if !routerProjectionMatches(node, contract) {
			continue
		}
		copy := *node
		copy.Meta = graphcopy.CloneMeta(node.Meta)
		if node.Kind == basetypes.KindContract {
			copy.Meta[basetypes.MetaContractMeta] = graphcopy.CloneMeta(contract.Meta)
		} else {
			clearRouterProjectionMetadata(copy.Meta)
			for key, value := range graphcopy.CloneMeta(contract.Meta) {
				copy.Meta[key] = value
			}
		}
		copy.Meta[basetypes.MetaContractID] = contract.ID
		copy.Meta[basetypes.MetaPath] = contract.Meta[basetypes.MetaPath]
		result = append(result, &copy)
	}
	return result
}

// routerProjectionMatches avoids updating another router at the same path or source line.
func routerProjectionMatches(node *basetypes.Node, contract contractmodel.Contract) bool {
	if node == nil || node.WorkspaceID != contract.WorkspaceID || node.ProjectID != contract.ProjectID || node.RepoPrefix != contract.RepoPrefix {
		return false
	}
	if node.ID == contract.NodeID {
		return true
	}
	return node.Kind == basetypes.KindEvent && node.Meta[basetypes.MetaEventKind] == basetypes.EventKindRoute &&
		node.Language == contract.Language && node.Meta[basetypes.MetaFramework] == contract.Meta[basetypes.MetaFramework] &&
		node.FilePath == contract.FilePath && node.StartLine == contract.Line && node.StartCol == contract.Column &&
		node.Meta[basetypes.MetaRouterSymbol] == contract.Meta[basetypes.MetaRouterSymbol] &&
		node.Meta[basetypes.MetaRouterScopeID] == contract.Meta[basetypes.MetaRouterScopeID] &&
		graphrelations.RouteMethod(node) == strings.ToUpper(fmt.Sprint(contract.Meta[basetypes.MetaMethod]))
}

// joinRouterPathParts joins ordered router prefix fragments.
func joinRouterPathParts(parts []string) string {
	result := ""
	for _, part := range parts {
		result = joinRouterPaths(result, part)
	}
	return result
}

// joinRouterPaths joins two route path fragments with one separator.
func joinRouterPaths(prefix, path string) string {
	if prefix == "" {
		return path
	}
	if path == "" {
		return prefix
	}
	return strings.TrimRight(prefix, "/") + "/" + strings.TrimLeft(path, "/")
}

// cloneContractMeta copies contract metadata before registry replacement.
func cloneContractMeta(meta map[string]any) map[string]any {
	clone := make(map[string]any, len(meta)+1)
	for key, value := range meta {
		clone[key] = value
	}
	return clone
}
