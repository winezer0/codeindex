// Package modulelink converts pre-module context into graph artifacts.
package modulelink

import (
	"path/filepath"

	"github.com/winezer0/codeindex/precontext/manifest"
	"github.com/winezer0/codeindex/precontext/workspace"
	"github.com/winezer0/parser/basetypes"
)

// BuildGraphArtifacts converts dependency manifests into module nodes and dependency edges.
func BuildGraphArtifacts(filePath string, specs []manifest.Spec) ([]*basetypes.Node, []*basetypes.Edge) {
	if len(specs) == 0 {
		return nil, nil
	}
	filePath = filepath.ToSlash(filePath)
	seen := make(map[string]struct{}, len(specs))
	nodes := make([]*basetypes.Node, 0, len(specs))
	edges := make([]*basetypes.Edge, 0, len(specs))
	for _, spec := range specs {
		id := manifest.ModuleNodeID(spec.Ecosystem, spec.Path, spec.Version)
		if _, ok := seen[id]; !ok {
			seen[id] = struct{}{}
			nodes = append(nodes, moduleNode(filePath, spec, id))
		}
		edges = append(edges, dependencyEdge(filePath, spec, id))
	}
	return nodes, edges
}

func moduleNode(filePath string, spec manifest.Spec, id string) *basetypes.Node {
	meta := map[string]any{
		basetypes.MetaEcosystem: spec.Ecosystem,
		basetypes.MetaPath:      spec.Path,
		basetypes.MetaVersion:   spec.Version,
		basetypes.MetaIndirect:  spec.Indirect,
	}
	if spec.Replace != "" {
		meta[basetypes.MetaReplace] = spec.Replace
	}
	return &basetypes.Node{
		ID:       id,
		Kind:     basetypes.KindModule,
		Name:     basetypes.ShortModuleName(spec.Path),
		PkgName:  spec.Path,
		FilePath: filePath,
		Language: spec.Ecosystem,
		Meta:     meta,
	}
}

func dependencyEdge(filePath string, spec manifest.Spec, id string) *basetypes.Edge {
	return &basetypes.Edge{
		From:       filePath,
		To:         id,
		Kind:       basetypes.EdgeDependsOnModule,
		SourceFile: filePath,
		Line:       spec.Line,
		Origin:     basetypes.OriginASTResolved,
	}
}

// BuildWorkspaceArtifacts converts workspace context into workspace nodes and member edges.
func BuildWorkspaceArtifacts(m *workspace.WorkspaceManifest, members []workspace.WorkspaceMember) (*basetypes.Node, []*basetypes.Edge) {
	if m == nil || len(members) == 0 {
		return nil, nil
	}
	rootDir := filepath.ToSlash(filepath.Dir(m.ManifestPath))
	rootID := workspace.WorkspaceRootNodeID(m.Ecosystem, rootDir)
	root := &basetypes.Node{
		ID:       rootID,
		Kind:     basetypes.KindPackage,
		Name:     "workspace:" + string(m.Ecosystem),
		FilePath: filepath.ToSlash(m.ManifestPath),
		Language: manifestLanguage(m.ManifestPath),
		Meta: map[string]any{
			basetypes.MetaPackageWorkspace: true,
			basetypes.MetaEcosystem:        string(m.Ecosystem),
			basetypes.MetaManifest:         filepath.ToSlash(m.ManifestPath),
			basetypes.MetaMemberCount:      len(members),
		},
	}
	edges := make([]*basetypes.Edge, 0, len(members))
	for _, member := range members {
		edges = append(edges, workspaceMemberEdge(rootID, m, member))
	}
	return root, edges
}

func workspaceMemberEdge(rootID string, m *workspace.WorkspaceManifest, member workspace.WorkspaceMember) *basetypes.Edge {
	return &basetypes.Edge{
		From:       rootID,
		To:         member.ManifestPath,
		Kind:       basetypes.EdgePackageWorkspaceMember,
		SourceFile: filepath.ToSlash(m.ManifestPath),
		Origin:     basetypes.OriginASTResolved,
		Meta: map[string]any{
			basetypes.MetaEcosystem: string(m.Ecosystem),
			basetypes.MetaMemberDir: member.Dir,
		},
	}
}

func manifestLanguage(manifestPath string) string {
	switch filepath.Base(manifestPath) {
	case "package.json":
		return "json"
	case "pnpm-workspace.yaml":
		return "yaml"
	case "Cargo.toml":
		return "toml"
	}
	return ""
}
