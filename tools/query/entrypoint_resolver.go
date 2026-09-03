package query

import (
	"context"
	"path"
	"sort"
	"strings"

	toolscontract "github.com/winezer0/codeindex/tools/contract"
	"github.com/winezer0/parser/basetypes"
)

// resolveCodeEntrypoints derives code entry points from persisted parser facts.
// It deliberately ignores entry_points metadata and framework_entry edges.
func (s *Service) resolveCodeEntrypoints(ctx context.Context, req toolscontract.FindEntrypointsRequest) ([]toolscontract.EntrypointFinding, int, bool, error) {
	filter := requestScopeFilter(req.WorkspaceID, req.RepoPrefix, req.ProjectID, req.ScopeID, req.Package, req.Language)
	nodes, err := readScopedNodes(ctx, s.store, deadCodeNodeKinds, filter)
	if err != nil {
		return nil, 0, false, err
	}
	budget := positiveOrDefault(req.ScanBudget, defaultScanBudget)
	scanLimit := min(len(nodes), budget)
	scannedNodes := nodes[:scanLimit]

	provides, err := s.store.EdgesByKindContext(ctx, basetypes.EdgeProvides)
	if err != nil {
		return nil, 0, false, wrapBackendError("entrypoint_provides", err)
	}
	annotated, err := s.store.EdgesByKindContext(ctx, basetypes.EdgeAnnotated)
	if err != nil {
		return nil, 0, false, wrapBackendError("entrypoint_annotations", err)
	}
	annotationIDs := make([]string, 0, len(annotated))
	for _, edge := range annotated {
		if edge != nil && edge.To != "" {
			annotationIDs = append(annotationIDs, edge.To)
		}
	}
	annotationNodes, err := s.store.GetNodesByIDsContext(ctx, uniqueStrings(annotationIDs))
	if err != nil {
		return nil, 0, false, wrapBackendError("entrypoint_annotation_nodes", err)
	}

	byID := make(map[string]*basetypes.Node, len(scannedNodes))
	for _, node := range scannedNodes {
		if node != nil && node.ID != "" {
			byID[node.ID] = node
		}
	}
	findings := make(map[string]*toolscontract.EntrypointFinding)
	add := func(node *basetypes.Node, kind string, evidence toolscontract.EntrypointEvidence) {
		if node == nil || node.ID == "" || kind == "" || !entrypointAllowed(node, filter, req.IncludeTests) {
			return
		}
		finding := findings[node.ID]
		if finding == nil {
			finding = &toolscontract.EntrypointFinding{Node: nodeInfo(node)}
			findings[node.ID] = finding
		}
		finding.Kinds = appendUnique(finding.Kinds, kind)
		if evidence.Type != "" {
			finding.Evidence = appendUniqueEntrypointEvidence(finding.Evidence, evidence)
		}
	}

	// Provides is the only API-entry signal. The code endpoint is From.
	for _, edge := range provides {
		if edge == nil || edge.Kind != basetypes.EdgeProvides {
			continue
		}
		node := byID[edge.From]
		if node == nil || !isCallableNode(node) {
			continue
		}
		if !nodeMatchesScopeFilter(node, filter) {
			continue
		}
		detail := edge.To
		if target := annotationNodes[edge.To]; target != nil && target.Name != "" {
			detail = target.Name
		}
		add(node, "api", toolscontract.EntrypointEvidence{Type: "provides", Detail: detail, SourceNode: edge.To, EdgeKind: string(edge.Kind)})
	}

	annotationsByNode := make(map[string][]string)
	for _, edge := range annotated {
		if edge == nil || edge.Kind != basetypes.EdgeAnnotated {
			continue
		}
		node := byID[edge.From]
		if node == nil || !isCallableNode(node) || !nodeMatchesScopeFilter(node, filter) {
			continue
		}
		name := annotationName(annotationNodes[edge.To], edge.To)
		if name == "" || isAPIAnnotation(name) {
			continue
		}
		annotationsByNode[node.ID] = append(annotationsByNode[node.ID], name)
	}
	for id, names := range annotationsByNode {
		node := byID[id]
		for _, name := range uniqueStrings(names) {
			if kind := runtimeAnnotationKind(name); kind != "" {
				add(node, kind, toolscontract.EntrypointEvidence{Type: "annotation", Detail: name, EdgeKind: string(basetypes.EdgeAnnotated)})
			}
		}
	}

	for _, node := range scannedNodes {
		if node == nil || !isCallableNode(node) {
			continue
		}
		if isMainFunction(node) {
			add(node, node.Language+":main", toolscontract.EntrypointEvidence{Type: "node_rule", Detail: "main function"})
		}
		if kind := conventionEntrypointKind(node); kind != "" {
			add(node, kind, toolscontract.EntrypointEvidence{Type: "path_rule", Detail: node.FilePath})
		}
	}

	result := make([]toolscontract.EntrypointFinding, 0, len(findings))
	for _, finding := range findings {
		sort.Strings(finding.Kinds)
		sort.SliceStable(finding.Evidence, func(i, j int) bool {
			if finding.Evidence[i].Type != finding.Evidence[j].Type {
				return finding.Evidence[i].Type < finding.Evidence[j].Type
			}
			return finding.Evidence[i].Detail < finding.Evidence[j].Detail
		})
		result = append(result, *finding)
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].Node.ID < result[j].Node.ID })
	truncated := len(nodes) > budget
	return result, scanLimit, truncated, nil
}

func isCallableNode(node *basetypes.Node) bool {
	return node != nil && (node.Kind == basetypes.KindFunction || node.Kind == basetypes.KindMethod)
}

func isMainFunction(node *basetypes.Node) bool {
	if !isCallableNode(node) || isTestNode(node) {
		return false
	}
	switch strings.ToLower(node.Language) {
	case "go":
		return node.Name == "main" && (node.PkgName == "" || node.PkgName == "main")
	case "java", "csharp", "rust", "kotlin", "swift":
		return strings.EqualFold(node.Name, "main")
	default:
		return false
	}
}

func conventionEntrypointKind(node *basetypes.Node) string {
	file := strings.ReplaceAll(node.FilePath, "\\", "/")
	segments := strings.Split(strings.Trim(path.Clean(file), "/"), "/")
	if strings.EqualFold(node.Language, "python") && (hasPathSegment(segments, "alembic") || hasPathSegment(segments, "migrations")) {
		if node.Name == "upgrade" || node.Name == "downgrade" {
			return "alembic:migration"
		}
	}
	if strings.EqualFold(node.Language, "typescript") || strings.EqualFold(node.Language, "javascript") {
		if nextKindForPath(file) != "" {
			return nextKindForPath(file)
		}
	}
	if strings.EqualFold(node.Language, "csharp") && (strings.EqualFold(path.Base(file), "program.cs") || strings.EqualFold(path.Base(file), "startup.cs")) {
		switch node.Name {
		case "Main", "Configure", "ConfigureServices":
			return "aspnet:host"
		}
	}
	return ""
}

func nextKindForPath(file string) string {
	ext := strings.ToLower(path.Ext(file))
	if ext != ".js" && ext != ".jsx" && ext != ".ts" && ext != ".tsx" {
		return ""
	}
	withoutExt := strings.TrimSuffix(file, path.Ext(file))
	segments := strings.Split(strings.Trim(path.Clean(withoutExt), "/"), "/")
	base := path.Base(withoutExt)
	if hasPathSegment(segments, "app") {
		switch base {
		case "route":
			return "nextjs:route"
		case "page", "layout", "loading", "error", "not-found", "template", "default", "global-error":
			return "nextjs:page"
		}
	}
	for i, segment := range segments {
		if segment == "pages" && i+1 < len(segments) && segments[i+1] == "api" {
			return "nextjs:api"
		}
		if segment == "pages" {
			return "nextjs:page"
		}
	}
	return ""
}

func hasPathSegment(segments []string, want string) bool {
	for _, segment := range segments {
		if strings.EqualFold(segment, want) {
			return true
		}
	}
	return false
}

func annotationName(node *basetypes.Node, id string) string {
	if node != nil && node.Name != "" {
		return strings.TrimPrefix(strings.TrimSpace(node.Name), "@")
	}
	name := id
	if index := strings.LastIndexAny(name, ":./"); index >= 0 {
		name = name[index+1:]
	}
	return strings.TrimPrefix(strings.TrimSpace(name), "@")
}

func isAPIAnnotation(name string) bool {
	switch strings.ToLower(strings.TrimPrefix(name, "@")) {
	case "requestmapping", "getmapping", "postmapping", "putmapping", "deletemapping", "patchmapping", "headmapping", "route", "get", "post", "put", "delete", "head", "options", "path", "webservlet":
		return true
	default:
		return strings.Contains(strings.ToLower(name), "route")
	}
}

func runtimeAnnotationKind(name string) string {
	switch strings.ToLower(strings.TrimPrefix(name, "@")) {
	case "scheduled":
		return "runtime:scheduled"
	case "eventlistener":
		return "runtime:event"
	case "kafkalistener", "rabbitlistener", "sqslistener":
		return "runtime:message"
	case "postconstruct":
		return "runtime:init"
	case "predestroy":
		return "runtime:destroy"
	case "test", "parameterizedtest", "repeatedtest", "beforeeach", "aftereach", "beforeall", "afterall":
		return "test"
	default:
		return ""
	}
}

func appendUnique(values []string, value string) []string {
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	return append(values, value)
}

func appendUniqueEntrypointEvidence(values []toolscontract.EntrypointEvidence, value toolscontract.EntrypointEvidence) []toolscontract.EntrypointEvidence {
	for _, existing := range values {
		if existing.Type == value.Type && existing.Detail == value.Detail && existing.SourceNode == value.SourceNode && existing.EdgeKind == value.EdgeKind {
			return values
		}
	}
	return append(values, value)
}
