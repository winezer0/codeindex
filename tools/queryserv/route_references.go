package queryserv

import (
	"context"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery/importbinding"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/lexical"
)

var routeReferenceName = regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$]*(?:\.[A-Za-z_$][A-Za-z0-9_$]*)?$`)

type routeReferenceFile struct {
	scope scope.CodeScope
	path  string
}

type routeReferenceIndex struct {
	files     map[routeReferenceFile]*lexical.Index
	fileNodes map[routeReferenceFile]*basetypes.Node
	packages  map[routeReferencePackage]*lexical.Package
	imports   map[routeReferenceFile][]graph_store.ImportBinding
	nodes     []*basetypes.Node
	paths     map[string]struct{}
}

// bindRouteReferences projects only references supported by persisted name authorities.
func (s *Service) bindRouteReferences(ctx context.Context, nodes []*basetypes.Node, paths map[string]struct{}, routes []toolscontract.RouteInfo) error {
	index := routeReferenceIndex{files: make(map[routeReferenceFile]*lexical.Index), fileNodes: make(map[routeReferenceFile]*basetypes.Node), packages: make(map[routeReferencePackage]*lexical.Package), imports: make(map[routeReferenceFile][]graph_store.ImportBinding), nodes: nodes, paths: paths}
	nodesByID := make(map[string]*basetypes.Node, len(nodes))
	wantedScopes := make(map[scope.CodeScope]bool)
	for _, route := range routes {
		node := route.Route
		wantedScopes[scope.CodeScope{WorkspaceID: node.WorkspaceID, ScopeID: node.ScopeID, RepoPrefix: node.RepoPrefix, ProjectID: node.ProjectID}] = true
	}
	reader, _ := s.store.(graph_store.ScopedImportBindingReader)
	for _, node := range nodes {
		if node != nil {
			nodesByID[node.ID] = node
		}
		if node == nil || node.Kind != basetypes.KindFile {
			continue
		}
		key := routeReferenceKey(node, node.FilePath)
		if !wantedScopes[key.scope] {
			continue
		}
		if _, allowed := paths[key.path]; !allowed {
			index.addPackageFile(node, nil)
			continue
		}
		fileIndex, err := lexical.Decode(node)
		if err != nil {
			return err
		}
		index.files[key] = fileIndex
		index.fileNodes[key] = node
		index.addPackageFile(node, fileIndex)
		if reader == nil || scope.ValidateCodeScope(key.scope) != nil {
			continue
		}
		bindings, err := importbinding.ListForFileInScope(ctx, reader, key.scope, key.path)
		if err != nil {
			return err
		}
		index.imports[key] = bindings
	}
	for item := range routes {
		route := &routes[item]
		node := nodesByID[route.Route.ID]
		if node == nil {
			continue
		}
		index.bindSequence(node, route.Participants)
		projectRouteApplicability(node, route.Path, route.Participants)
		for _, sequence := range route.ParticipantAlternatives {
			index.bindSequence(node, sequence)
			projectRouteApplicability(node, route.Path, sequence)
		}
		appendBoundMiddleware(route, nodesByID)
	}
	return nil
}

// appendBoundMiddleware makes imported aliases available through the existing context projection.
func appendBoundMiddleware(route *toolscontract.RouteInfo, nodes map[string]*basetypes.Node) {
	filterExcludedMiddleware(route)
	seen := make(map[string]bool)
	for _, node := range route.Middleware {
		seen[node.ID] = true
	}
	sequences := append([][]basetypes.RouteParticipant{route.Participants}, route.ParticipantAlternatives...)
	for _, sequence := range sequences {
		for _, participant := range sequence {
			if participant.Role != basetypes.RouteParticipantRoleMiddleware || participant.BindingState != basetypes.RouteReferenceResolved || participant.Applicability == basetypes.RouteApplicabilityExcluded || seen[participant.TargetID] {
				continue
			}
			if node := nodes[participant.TargetID]; node != nil {
				route.Middleware = append(route.Middleware, nodeInfo(node))
				seen[node.ID] = true
			}
		}
	}
	sort.SliceStable(route.Middleware, func(i, j int) bool { return route.Middleware[i].ID < route.Middleware[j].ID })
}

// routeReferenceKey isolates file facts by the complete persisted project identity.
func routeReferenceKey(node *basetypes.Node, path string) routeReferenceFile {
	return routeReferenceFile{scope: scope.CodeScope{WorkspaceID: node.WorkspaceID, ScopeID: node.ScopeID, RepoPrefix: node.RepoPrefix, ProjectID: node.ProjectID}, path: filepath.ToSlash(path)}
}

// bindSequence clears stale bindings and preserves uncertainty for every expression.
func (index *routeReferenceIndex) bindSequence(route *basetypes.Node, sequence []basetypes.RouteParticipant) {
	for item := range sequence {
		participant := &sequence[item]
		participant.TargetID, participant.BindingState = "", basetypes.RouteReferenceUnresolved
		if participant.SourceFile == "" {
			participant.SourceFile = route.FilePath
		}
		key := routeReferenceKey(route, participant.SourceFile)
		if _, allowed := index.paths[key.path]; !allowed || !routeReferenceName.MatchString(participant.Expression) || participant.Kind == basetypes.RouteParticipantUnknown {
			continue
		}
		if target := index.referenceTarget(key, *participant); target != nil {
			participant.TargetID, participant.BindingState = target.ID, basetypes.RouteReferenceResolved
		}
	}
}

// referenceTarget follows the selected lexical slot, never a project-wide name fallback.
func (index *routeReferenceIndex) referenceTarget(key routeReferenceFile, participant basetypes.RouteParticipant) *basetypes.Node {
	fileIndex := index.files[key]
	if fileIndex == nil {
		return nil
	}
	parts := strings.Split(participant.Expression, ".")
	selected := fileIndex.Lookup(parts[0], basetypes.LexicalPosition{Line: participant.Line, Column: participant.Column})
	if selected.State == basetypes.LexicalAbsent && len(parts) == 1 {
		return index.packageTarget(key, parts[0], selected)
	}
	if selected.State != basetypes.LexicalBound || selected.Dynamic {
		return nil
	}
	if selected.Binding.Kind == basetypes.LexicalImport {
		return index.importTarget(key, parts, selected.Binding)
	}
	if len(parts) != 1 {
		return nil
	}
	position := selected.Binding.Declaration
	if selected.Binding.CallableDeclaration != nil && selected.Binding.Stable {
		position = *selected.Binding.CallableDeclaration
	} else if selected.Binding.Kind != basetypes.LexicalFunction {
		return nil
	}
	var target *basetypes.Node
	for _, node := range index.nodes {
		if !routeReferenceNodeAllowed(key, node) || filepath.ToSlash(node.FilePath) != key.path || !lexical.ContainsDeclaration(node, []basetypes.LexicalPosition{position}) {
			continue
		}
		if target != nil && target.ID != node.ID {
			return nil
		}
		target = node
	}
	return target
}

// importTarget requires an exact selected import site and one resolved target unit.
func (index *routeReferenceIndex) importTarget(key routeReferenceFile, parts []string, selected basetypes.LexicalBindingFact) *basetypes.Node {
	var binding *graph_store.ImportBinding
	for _, item := range index.imports[key] {
		if item.LocalName != parts[0] || item.StartLine != selected.Declaration.Line || item.ResolutionState != basetypes.ResolutionResolved || item.TargetUnitID == "" {
			continue
		}
		if binding != nil {
			return nil
		}
		copy := item
		binding = &copy
	}
	if binding == nil {
		return nil
	}
	if len(parts) == 2 && binding.BindingKind != basetypes.ImportBindingKindNamespace && binding.BindingKind != basetypes.ImportBindingKindPackage {
		return nil
	}
	name := binding.ImportedName
	if len(parts) == 2 {
		name = parts[1]
	}
	if name == "" {
		return nil
	}
	return importbinding.ResolveReExport(binding.TargetUnitID, name, routeExportIndex{index: index, scope: key})
}

// routeReferenceNodeAllowed excludes other projects and non-callable graph entities.
func routeReferenceNodeAllowed(key routeReferenceFile, node *basetypes.Node) bool {
	return node != nil && routeReferenceKey(node, key.path).scope == key.scope &&
		(node.Kind == basetypes.KindFunction || node.Kind == basetypes.KindMethod || node.Kind == basetypes.KindClosure)
}
