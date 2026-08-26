package passes

import (
	"context"
	"path"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

func dynamicImportIsShadowed(edge *basetypes.Edge) bool {
	if edge == nil || edge.Meta == nil {
		return false
	}
	shadowed, _ := edge.Meta[basetypes.MetaImportShadowed].(bool)
	return shadowed
}

func dynamicImportConstraintFor(ctx context.Context, g graph_store.ContextReader, edge *basetypes.Edge, caller *basetypes.Node, fact basetypes.DynamicCallFact) (dynamicImportConstraint, error) {
	constraint := dynamicImportConstraint{}
	if edge != nil && edge.Meta != nil {
		if shadowed, _ := edge.Meta[basetypes.MetaImportShadowed].(bool); shadowed {
			return constraint, nil
		}
		constraint.importPath, _ = edge.Meta[basetypes.MetaImportPath].(string)
		constraint.importedName, _ = edge.Meta[basetypes.MetaImportedName].(string)
		localName, _ := edge.Meta[basetypes.MetaImportLocalName].(string)
		constraint.direct = constraint.importPath != "" && localName == fact.Receiver
	}
	if constraint.direct || caller == nil || caller.ScopeID == "" {
		return constraint, nil
	}
	reader, ok := g.(graph_store.ScopedImportBindingReader)
	if !ok {
		return constraint, nil
	}
	codeScope := scope.CodeScope{WorkspaceID: caller.WorkspaceID, RepoPrefix: caller.RepoPrefix, ProjectID: caller.ProjectID, ScopeID: caller.ScopeID}
	filePath := caller.FilePath
	if filePath == "" && edge != nil {
		filePath = edge.SourceFile
	}
	if filePath == "" {
		return constraint, nil
	}
	if binding, found, err := reader.FindImportBindingInScopeContext(ctx, codeScope, filePath, fact.Receiver); err != nil {
		return dynamicImportConstraint{}, err
	} else if found {
		return dynamicImportConstraint{importPath: binding.ImportPath, importedName: binding.ImportedName, direct: true}, nil
	}
	receiverType := dynamicReceiverType(edge)
	if receiverType == "" {
		return constraint, nil
	}
	binding, found, err := reader.FindImportBindingInScopeContext(ctx, codeScope, filePath, receiverType)
	if err != nil || !found {
		return constraint, err
	}
	return dynamicImportConstraint{importPath: binding.ImportPath, importedName: binding.ImportedName}, nil
}

func dynamicCandidateMatchesImport(caller, candidate *basetypes.Node, importPath string) bool {
	if candidate == nil || strings.TrimSpace(importPath) == "" {
		return false
	}
	if candidate.PkgName == importPath {
		return true
	}
	candidatePath := canonicalDynamicPath(candidate.FilePath)
	if candidatePath == "" {
		return false
	}
	rawImport := strings.TrimSpace(strings.ReplaceAll(importPath, "\\", "/"))
	relativeImport := strings.HasPrefix(rawImport, "./") || strings.HasPrefix(rawImport, "../")
	cleanImport := canonicalDynamicPath(rawImport)
	if relativeImport {
		callerPath := ""
		if caller != nil {
			callerPath = canonicalDynamicPath(caller.FilePath)
		}
		cleanImport = path.Clean(path.Join(path.Dir(callerPath), cleanImport))
	}
	withoutExt := strings.TrimSuffix(candidatePath, path.Ext(candidatePath))
	return withoutExt == cleanImport || withoutExt == path.Join(cleanImport, "index") ||
		strings.HasSuffix(withoutExt, "/"+cleanImport)
}

func canonicalDynamicPath(value string) string {
	value = strings.TrimSpace(strings.ReplaceAll(value, "\\", "/"))
	if value == "" {
		return ""
	}
	return path.Clean(value)
}

func isConcreteImportedName(name string) bool {
	return name != "" && name != "*" && name != "default"
}

func simpleDynamicTypeName(name string) string {
	name = strings.TrimPrefix(strings.TrimSpace(name), "*")
	if index := strings.LastIndexAny(name, "/."); index >= 0 {
		return name[index+1:]
	}
	return name
}
