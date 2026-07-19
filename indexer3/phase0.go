package indexer3

import (
	"os"
	"path/filepath"

	"github.com/winezer0/codeindex/modules"
	"github.com/winezer0/codeindex/resolver3/imports"
	"github.com/winezer0/parser/basetypes"
)

// Phase0PreScan scans the repository root for dependency manifests and builds
// module nodes + dependency edges in the graph before per-file parsing.
// Also pre-loads TypeScript path alias collections into cache for Phase 2.
func (idx *Indexer3) Phase0PreScan(absRoot string) {
	if idx.graph == nil || absRoot == "" {
		return
	}
	root := idx.effectiveAbsRoot(absRoot)
	if idx.rootPath == "" {
		idx.rootPath = root
	}

	// 1. Detect and parse all manifest files
	specs := scanManifests(root)
	idx.moduleSpecs = specs

	// 2. Build module nodes and dependency edges
	nodes, edges := modules.BuildGraphArtifacts("", specs)
	for _, n := range nodes {
		idx.graph.AddNode(n)
	}
	for _, e := range edges {
		idx.graph.AddEdge(e)
	}

	// 3. Detect package-manager workspaces
	if ws := modules.DetectWorkspace(root); ws != nil {
		members := modules.ResolveWorkspaceMembers(root, ws)
		wsNode, wsEdges := modules.BuildWorkspaceArtifacts(ws, members)
		if wsNode != nil {
			idx.graph.AddNode(wsNode)
		}
		for _, e := range wsEdges {
			idx.graph.AddEdge(e)
		}

		// Link imports in manifest files to module nodes
		importNodes := idx.collectImportNodes()
		modules.LinkImportsIn(idx.graph, importNodes, specs, "")
	}

	// 4. Pre-load TypeScript path alias collection into cache for Phase 2.
	//    This avoids re-scanning tsconfig.json files during edge resolution.
	if idx.tsalias != nil {
		idx.tsalias.LoadCollection(idx.repoPrefix, root)
	}

	// 5. Build project package name index for Phase 2 import resolution.
	//    Maps logical package names to physical directory paths.
	if idx.packageIndex == nil {
		idx.packageIndex = modules.NewPackageIndex()
	}
	idx.packageIndex.ScanRepo(root)
	imports.SetPackageIndex(idx.packageIndex)
}

// scanManifests walks the repo root and parses all detected manifest files.
func scanManifests(absRoot string) []modules.Spec {
	var allSpecs []modules.Spec

	// Go modules
	if data, err := os.ReadFile(filepath.Join(absRoot, "go.mod")); err == nil {
		allSpecs = append(allSpecs, modules.ParseGoMod(data)...)
	}

	// Node.js (package.json)
	if data, err := os.ReadFile(filepath.Join(absRoot, "package.json")); err == nil {
		allSpecs = append(allSpecs, modules.ParsePackageJSON(data)...)
	}

	// Python (requirements.txt / pyproject.toml)
	if data, err := os.ReadFile(filepath.Join(absRoot, "requirements.txt")); err == nil {
		allSpecs = append(allSpecs, modules.ParseRequirementsTxt(data)...)
	} else if data, err := os.ReadFile(filepath.Join(absRoot, "pyproject.toml")); err == nil {
		allSpecs = append(allSpecs, modules.ParsePyProject(data)...)
	}

	// Rust (Cargo.toml)
	if data, err := os.ReadFile(filepath.Join(absRoot, "Cargo.toml")); err == nil {
		allSpecs = append(allSpecs, modules.ParseCargoToml(data)...)
	}

	// Java (pom.xml)
	if data, err := os.ReadFile(filepath.Join(absRoot, "pom.xml")); err == nil {
		allSpecs = append(allSpecs, modules.ParsePomXML(data)...)
	}

	return allSpecs
}

// collectImportNodes returns all KindImport nodes from the graph.
// Uses AllNodes because at Phase 0 time, nodes have not yet been assigned
// a RepoPrefix and therefore are not indexed in any byRepo bucket.
func (idx *Indexer3) collectImportNodes() []*basetypes.Node {
	var imports []*basetypes.Node
	for _, n := range idx.graph.AllNodes() {
		if n != nil && n.Kind == basetypes.KindImport {
			imports = append(imports, n)
		}
	}
	return imports
}
