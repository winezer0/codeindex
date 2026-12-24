package routemap

import (
	"path/filepath"
	"strconv"
	"strings"

	externalroutemap "github.com/emm5317/routemap"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/graphrelations"
)

func routeMapRepoPath(repoRoot, moduleRoot, routeFile string) (string, bool) {
	if routeFile == "" {
		return "", false
	}
	absPath := routeFile
	if !filepath.IsAbs(absPath) {
		absPath = filepath.Join(moduleRoot, filepath.FromSlash(routeFile))
	}
	relPath, err := filepath.Rel(repoRoot, absPath)
	if err != nil || filepath.IsAbs(relPath) || strings.HasPrefix(filepath.ToSlash(relPath), "../") {
		return "", false
	}
	return filepath.ToSlash(relPath), true
}

func routeMapResolution(confidence externalroutemap.Confidence) (string, string) {
	if confidence == externalroutemap.ConfidenceExact || confidence == externalroutemap.ConfidenceHigh {
		return basetypes.RouterResolutionResolved, basetypes.OriginASTInferred
	}
	return basetypes.RouterResolutionCandidate, basetypes.OriginASTInferredFallback
}

func routeMapHandlers(handler string) []string {
	if strings.TrimSpace(handler) == "" {
		return nil
	}
	return []string{strings.TrimSpace(handler)}
}

func routeMapMiddleware(values []externalroutemap.MiddlewareRef) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		if name := strings.TrimSpace(value.Name); name != "" {
			result = append(result, name)
		}
	}
	return result
}

func routeMapRouteMeta(method, path string, route externalroutemap.Route, state, origin string, handlers, middlewares, params []string) map[string]any {
	meta := map[string]any{
		basetypes.MetaEventKind:             basetypes.EventKindRoute,
		basetypes.MetaPath:                  path,
		basetypes.MetaHTTPMethod:            method,
		basetypes.MetaFramework:             route.Framework,
		basetypes.MetaContractID:            graphrelations.BuildContractID("http", method, path),
		basetypes.MetaRouterOperation:       basetypes.RouterOperationRoute,
		basetypes.MetaRouterSymbol:          route.Handler,
		basetypes.MetaRouterFrameworkProof:  "routemap",
		basetypes.MetaRouterRawPath:         route.Path,
		basetypes.MetaRouterResolutionState: state,
		basetypes.MetaOrigin:                origin,
	}
	if route.GroupPath != "" {
		meta[basetypes.MetaRouterParent] = route.GroupPath
	}
	if len(handlers) > 0 {
		meta[basetypes.MetaRouteHandlers] = handlers
	}
	if len(middlewares) > 0 {
		meta[basetypes.MetaRouteMiddlewares] = middlewares
	}
	if len(params) > 0 {
		meta[basetypes.MetaPathParams] = params
	}
	if route.Conditional {
		meta[basetypes.MetaRouterDiagnostics] = []string{"conditional_registration"}
	}
	return meta
}

func routeMapContractMeta(meta map[string]any, contractID string, handlers, middlewares []string) map[string]any {
	contractMeta := make(map[string]any, len(meta)+4)
	for key, value := range meta {
		contractMeta[key] = value
	}
	contractMeta[basetypes.MetaContractID] = contractID
	contractMeta[basetypes.MetaMethod] = meta[basetypes.MetaHTTPMethod]
	contractMeta[basetypes.MetaLanguage] = basetypes.LanguageGo
	if len(handlers) > 0 {
		contractMeta[basetypes.MetaRouteHandlers] = handlers
	}
	if len(middlewares) > 0 {
		contractMeta[basetypes.MetaRouteMiddlewares] = middlewares
	}
	return contractMeta
}

func mergeRouteMapEvent(existing *basetypes.Node, method, path, filePath string, line int, projectID, scopeID, repoPrefix, workspaceID string, meta map[string]any) *basetypes.Node {
	if existing != nil {
		copy := *existing
		copy.Meta = mergeRouteMapMeta(existing.Meta, meta)
		return &copy
	}
	node := &basetypes.Node{Kind: basetypes.KindEvent, Name: path, FilePath: filePath, StartLine: line,
		Language: basetypes.LanguageGo, Ecosys: meta[basetypes.MetaFramework].(string), RepoPrefix: repoPrefix,
		WorkspaceID: workspaceID, ProjectID: projectID, ScopeID: scopeID, Meta: meta}
	node.InitNodeID()
	return node
}

func mergeRouteMapContract(existing *basetypes.Node, contractID, filePath string, line int, projectID, scopeID, repoPrefix, workspaceID string, meta map[string]any, handler *basetypes.Node) *basetypes.Node {
	if existing != nil {
		copy := *existing
		copy.Meta = mergeRouteMapMeta(existing.Meta, map[string]any{basetypes.MetaContractMeta: meta})
		if handler != nil {
			if _, exists := copy.Meta[basetypes.MetaSymbolID]; !exists || copy.Meta[basetypes.MetaSymbolID] == "" {
				copy.Meta[basetypes.MetaSymbolID] = handler.ID
			}
		}
		return &copy
	}
	contractMeta := map[string]any{basetypes.MetaContractType: basetypes.ContractHTTP, basetypes.MetaRole: "provider",
		basetypes.MetaSymbolID: nodeID(handler), basetypes.MetaLine: line, basetypes.MetaContractOrigin: meta[basetypes.MetaOrigin],
		basetypes.MetaContractID: contractID, basetypes.MetaContractMeta: meta, basetypes.MetaPath: meta[basetypes.MetaPath]}
	node := &basetypes.Node{Kind: basetypes.KindContract, Name: contractID, QualName: contractID, TypeName: "provider",
		FilePath: filePath, StartLine: line, Language: basetypes.LanguageGo, RepoPrefix: repoPrefix,
		WorkspaceID: workspaceID, ProjectID: projectID, ScopeID: scopeID, Meta: contractMeta}
	node.InitNodeID()
	node.Meta[basetypes.MetaContractNodeID] = node.ID
	return node
}

func mergeRouteMapMeta(existing, incoming map[string]any) map[string]any {
	merged := make(map[string]any, len(existing)+len(incoming))
	for key, value := range existing {
		merged[key] = value
	}
	for key, value := range incoming {
		if key == basetypes.MetaContractMeta {
			current, currentOK := merged[key].(map[string]any)
			incomingMeta, incomingOK := value.(map[string]any)
			if currentOK && incomingOK {
				merged[key] = mergeRouteMapMeta(current, incomingMeta)
				continue
			}
		}
		merged[key] = value
	}
	return merged
}

func routeMapContractKey(file string, line int, meta map[string]any) string {
	return file + "\x00" + stringValue(meta[basetypes.MetaContractID]) + "\x00" + intString(line)
}

// routeMapRegistrationKey adapts the external provider's line-only registration identity.
// A column can be reused only when this coarse key selects a unique parser fact.
func routeMapRegistrationKey(node *basetypes.Node) string {
	return strings.Join([]string{node.ScopeID, node.ProjectID, node.Language, node.FilePath,
		intString(node.StartLine), graphrelations.RouteMethod(node), graphrelations.RoutePath(node)}, "\x00")
}

// indexUniqueRouteMapNode keeps ambiguous line-only matches unresolved, independent of insertion order.
func indexUniqueRouteMapNode(index map[string]*basetypes.Node, key string, node *basetypes.Node) {
	previous, exists := index[key]
	if !exists {
		index[key] = node
		return
	}
	if previous == nil {
		return
	}
	if previous.ID != node.ID || previous.StartCol != node.StartCol {
		index[key] = nil
		return
	}
	index[key] = node
}

func stringValue(value any) string {
	result, _ := value.(string)
	return result
}

func intString(value int) string {
	return strconv.Itoa(value)
}

func nodeID(node *basetypes.Node) string {
	if node == nil {
		return ""
	}
	return node.ID
}

func (s *routeMapSnapshot) callableAt(file string, line int, projectID string) *basetypes.Node {
	for _, node := range s.nodes {
		if node == nil || node.FilePath != file || node.ProjectID != projectID || line < node.StartLine || (node.EndLine > 0 && line > node.EndLine) {
			continue
		}
		if node.Kind == basetypes.KindFunction || node.Kind == basetypes.KindMethod {
			return node
		}
	}
	return nil
}

func (s *routeMapSnapshot) findHandler(handler, projectID string) *basetypes.Node {
	name := strings.TrimSpace(handler)
	if index := strings.LastIndexByte(name, '.'); index >= 0 {
		name = name[index+1:]
	}
	var match *basetypes.Node
	for _, node := range s.nodes {
		if node == nil || node.ProjectID != projectID || (node.Kind != basetypes.KindFunction && node.Kind != basetypes.KindMethod) || node.Name != name {
			continue
		}
		if match != nil {
			return nil
		}
		match = node
	}
	return match
}
