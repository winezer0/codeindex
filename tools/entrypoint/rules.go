package entrypoint

import (
	"context"
	"path"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/pkg/excludes"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

func isMainFunction(node *basetypes.Node) bool {
	if node == nil || !isPublicCallableNode(node) || isTestNode(node) {
		return false
	}
	rule, ok := entrypointLanguageRules[normalizedEntrypointLanguage(node.Language)]
	if !ok || node.Name != rule.name || !arityMatches(node, rule.arities...) {
		return false
	}
	if rule.requiresPackageMain && node.PkgName != "main" {
		return false
	}
	return !rule.requiresStatic || metaBool(node, basetypes.MetaIsStatic)
}

func arityMatches(node *basetypes.Node, accepted ...int) bool {
	if node == nil || node.ArgCount == nil {
		return false
	}
	for _, arity := range accepted {
		if node.ArgCount.Contains(arity) && node.ArgCount.Min == arity && node.ArgCount.Max != nil && *node.ArgCount.Max == arity {
			return true
		}
	}
	return false
}

func conventionEntrypointKind(node *basetypes.Node) string {
	if node == nil || !isPublicCallableNode(node) {
		return ""
	}
	file := strings.ReplaceAll(node.FilePath, "\\", "/")
	segments := strings.Split(strings.Trim(path.Clean(file), "/"), "/")
	if strings.EqualFold(node.Language, "python") && (hasPathSegment(segments, "alembic") || hasPathSegment(segments, "migrations")) {
		if node.Name == "upgrade" || node.Name == "downgrade" {
			return "alembic:migration"
		}
	}
	if strings.EqualFold(node.Language, "typescript") || strings.EqualFold(node.Language, "javascript") {
		return nextKindForPath(file)
	}
	if strings.EqualFold(node.Language, "csharp") && (strings.EqualFold(path.Base(file), "program.cs") || strings.EqualFold(path.Base(file), "startup.cs")) {
		switch node.Name {
		case "Main", "Configure", "ConfigureServices", "CreateHostBuilder":
			return "aspnet:host"
		}
	}
	return ""
}

func moduleEntrypointKind(node *basetypes.Node) string {
	if node == nil || node.Kind != basetypes.KindFile {
		return ""
	}
	file := strings.ReplaceAll(node.FilePath, "\\", "/")
	base := strings.ToLower(path.Base(file))
	language := normalizedEntrypointLanguage(node.Language)
	switch language {
	case "python":
		if base == "__main__.py" || metaBool(node, basetypes.MetaScriptEntrypoint) {
			return "python:module"
		}
	case "csharp":
		if metaBool(node, basetypes.MetaTopLevelStatements) {
			return "csharp:module"
		}
	case "php":
		if base == "artisan" || hasPathSegment(strings.Split(strings.Trim(file, "/"), "/"), "bin/console") || (base == "index.php" && hasPathSegment(strings.Split(strings.Trim(file, "/"), "/"), "public")) {
			return "php:module"
		}
	case "javascript", "typescript":
		if base == "main.js" || base == "main.ts" || base == "server.js" || base == "server.ts" || base == "cli.js" || base == "cli.ts" {
			return language + ":module"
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
	base := strings.ToLower(path.Base(withoutExt))
	if hasPathSegment(segments, "app") {
		switch base {
		case "route":
			return "nextjs:route"
		case "page", "layout", "loading", "error", "not-found", "template", "default", "global-error":
			return "nextjs:page"
		}
	}
	for i, segment := range segments {
		if strings.EqualFold(segment, "pages") && i+1 < len(segments) && strings.EqualFold(segments[i+1], "api") {
			return "nextjs:api"
		}
		if strings.EqualFold(segment, "pages") {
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

type entrypointLanguageRule struct {
	name                string
	arities             []int
	requiresStatic      bool
	requiresPackageMain bool
}

var entrypointLanguageRules = map[string]entrypointLanguageRule{
	"c":      {name: "main", arities: []int{0, 2}},
	"cpp":    {name: "main", arities: []int{0, 2}},
	"csharp": {name: "Main", arities: []int{0, 1}, requiresStatic: true},
	"go":     {name: "main", arities: []int{0}, requiresPackageMain: true},
	"java":   {name: "main", arities: []int{1}, requiresStatic: true},
	"kotlin": {name: "main", arities: []int{0, 1}},
	"rust":   {name: "main", arities: []int{0}},
}

func normalizedEntrypointLanguage(language string) string {
	language = strings.ToLower(strings.TrimSpace(language))
	switch language {
	case "c++", "cxx":
		return "cpp"
	case "cs", "c#":
		return "csharp"
	default:
		return language
	}
}

func metaBool(node *basetypes.Node, key string) bool {
	if node == nil || node.Meta == nil {
		return false
	}
	switch value := node.Meta[key].(type) {
	case bool:
		return value
	case string:
		return strings.EqualFold(strings.TrimSpace(value), "true")
	default:
		return false
	}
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
	lower := strings.ToLower(strings.TrimPrefix(name, "@"))
	switch lower {
	case "requestmapping", "getmapping", "postmapping", "putmapping", "deletemapping", "patchmapping", "headmapping", "route", "get", "post", "put", "delete", "head", "options", "path", "webservlet":
		return true
	default:
		return strings.Contains(lower, "route")
	}
}

func runtimeAnnotationKind(name string) string {
	lower := strings.ToLower(strings.TrimPrefix(name, "@"))
	switch lower {
	case "scheduled":
		return "runtime:scheduled"
	case "eventlistener", "transactionaleventlistener":
		return "runtime:event"
	case "postconstruct":
		return "runtime:init"
	case "predestroy":
		return "runtime:destroy"
	case "test", "parameterizedtest", "repeatedtest", "beforeeach", "aftereach", "beforeall", "afterall":
		return "test"
	}
	if strings.Contains(lower, "listener") || strings.Contains(lower, "consumer") || strings.Contains(lower, "subscriber") || strings.Contains(lower, "stream") || strings.Contains(lower, "mqtt") {
		return "runtime:message"
	}
	return ""
}

func entrypointAllowed(node *basetypes.Node, filter toolscontract.ScopeFilter, includeTests bool) bool {
	return nodeMatchesScopeFilter(node, filter) && (includeTests || !isTestNode(node))
}

func isTestNode(node *basetypes.Node) bool {
	if node == nil {
		return false
	}
	if excludes.IsTestPath(node.FilePath) {
		return true
	}
	name := node.Name
	switch {
	case strings.EqualFold(node.Language, "go") && (strings.HasPrefix(name, "Test") || strings.HasPrefix(name, "Benchmark") || strings.HasPrefix(name, "Example")):
		return true
	case strings.EqualFold(node.Language, "python") && strings.HasPrefix(name, "test_"):
		return true
	case strings.EqualFold(node.Language, "rust") && strings.HasPrefix(name, "test_"):
		return true
	}
	return false
}

func requestScopeFilter(workspaceID, repoPrefix, projectID, scopeID, packageName, language string) toolscontract.ScopeFilter {
	return toolscontract.ScopeFilter{WorkspaceID: workspaceID, RepoPrefix: repoPrefix, ProjectID: projectID, ScopeID: scopeID, Package: strings.TrimSpace(packageName), Language: strings.ToLower(strings.TrimSpace(language))}
}

func nodeMatchesScopeFilter(node *basetypes.Node, filter toolscontract.ScopeFilter) bool {
	if node == nil {
		return false
	}
	return (filter.WorkspaceID == "" || node.WorkspaceID == filter.WorkspaceID) &&
		(filter.RepoPrefix == "" || node.RepoPrefix == filter.RepoPrefix) &&
		(filter.ProjectID == "" || node.ProjectID == filter.ProjectID) &&
		(filter.ScopeID == "" || node.ScopeID == filter.ScopeID) &&
		(filter.Package == "" || node.PkgName == filter.Package) &&
		(filter.Language == "" || strings.EqualFold(node.Language, filter.Language))
}

func filterNodesByScope(nodes []*basetypes.Node, filter toolscontract.ScopeFilter) []*basetypes.Node {
	out := make([]*basetypes.Node, 0, len(nodes))
	for _, node := range nodes {
		if nodeMatchesScopeFilter(node, filter) {
			out = append(out, node)
		}
	}
	return out
}

func readScopedNodes(ctx context.Context, store graph_store.ContextReader, kinds []basetypes.NodeKind, filter toolscontract.ScopeFilter) ([]*basetypes.Node, error) {
	var nodes []*basetypes.Node
	if len(kinds) == 0 {
		var err error
		nodes, err = graph_store.ReadAllNodesWithoutValueFlowDiagnosticsStrict(ctx, store)
		if err != nil {
			return nil, wrapBackendError("all_nodes", err)
		}
	} else {
		for _, kind := range kinds {
			kindNodesSeq, err := graph_store.ReadNodesByKindWithoutValueFlowDiagnosticsStrict(ctx, store, kind)
			if err != nil {
				return nil, wrapBackendError("nodes_by_kind", err)
			}
			for node := range kindNodesSeq {
				nodes = append(nodes, node)
			}
		}
	}
	nodes = filterNodesByScope(nodes, filter)
	sortNodes(nodes)
	return nodes, nil
}

func optionalFilter(value string) []string {
	if value == "" {
		return nil
	}
	return []string{value}
}

func sortNodes(nodes []*basetypes.Node) {
	sort.SliceStable(nodes, func(i, j int) bool {
		if nodes[i] == nil || nodes[j] == nil {
			return nodes[j] != nil
		}
		return nodes[i].ID < nodes[j].ID
	})
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]bool, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value != "" && !seen[value] {
			seen[value] = true
			out = append(out, value)
		}
	}
	sort.Strings(out)
	return out
}

func nodeInfo(node *basetypes.Node) toolscontract.NodeInfo {
	if node == nil {
		return toolscontract.NodeInfo{}
	}
	return toolscontract.NodeInfo{ID: node.ID, Kind: node.Kind, Name: node.Name, QualName: node.QualName, Package: node.PkgName, FilePath: node.FilePath, StartLine: node.StartLine, EndLine: node.EndLine, Language: node.Language, RepoPrefix: node.RepoPrefix, WorkspaceID: node.WorkspaceID, ProjectID: node.ProjectID, ScopeID: node.ScopeID}
}

func positiveOrDefault(value, fallback int) int {
	if value > 0 {
		return value
	}
	return fallback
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
		if existing.Type == value.Type && existing.Detail == value.Detail && existing.SourceNode == value.SourceNode && existing.EdgeKind == value.EdgeKind && existing.ContractNode == value.ContractNode {
			return values
		}
	}
	return append(values, value)
}

func wrapBackendError(op string, err error) error {
	return toolscontract.WrapBackendError(op, err)
}
