package indexer3

import (
	"os"
	"path/filepath"

	modules2 "github.com/winezer0/codeindex/precontext/modules"
	"github.com/winezer0/codeindex/precontext/packageindex"
)

// Phase0PreScan 扫描仓库根目录并准备 parser context 所需的前置上下文。
func (idx *Indexer3) Phase0PreScan(absRoot string) {
	if absRoot == "" {
		return
	}
	root := idx.effectiveAbsRoot(absRoot)
	if idx.rootPath == "" {
		idx.rootPath = root
	}

	// 1. Detect and parse all manifest files
	specs := scanManifests(root)
	idx.moduleSpecs = specs

	// 2. Pre-load TypeScript path alias collection into cache for later phases.
	//    This avoids re-scanning tsconfig.json files during edge resolution.
	if idx.tsalias != nil {
		idx.tsalias.LoadCollection(idx.repoPrefix, root)
	}

	// 3. Build project package name index for later import resolution.
	//    Maps logical package names to physical directory paths.
	if idx.packageIndex == nil {
		idx.packageIndex = packageindex.NewPackageIndex()
	}
	idx.packageIndex.ScanRepo(root)
}

// scanManifests walks the repo root and parses all detected manifest files.
func scanManifests(absRoot string) []modules2.Spec {
	var allSpecs []modules2.Spec

	// Go modules
	if data, err := os.ReadFile(filepath.Join(absRoot, "go.mod")); err == nil {
		allSpecs = append(allSpecs, modules2.ParseGoMod(data)...)
	}

	// Node.js (package.json)
	if data, err := os.ReadFile(filepath.Join(absRoot, "package.json")); err == nil {
		allSpecs = append(allSpecs, modules2.ParsePackageJSON(data)...)
	}

	// Python (requirements.txt / pyproject.toml)
	if data, err := os.ReadFile(filepath.Join(absRoot, "requirements.txt")); err == nil {
		allSpecs = append(allSpecs, modules2.ParseRequirementsTxt(data)...)
	} else if data, err := os.ReadFile(filepath.Join(absRoot, "pyproject.toml")); err == nil {
		allSpecs = append(allSpecs, modules2.ParsePyProject(data)...)
	}

	// Rust (Cargo.toml)
	if data, err := os.ReadFile(filepath.Join(absRoot, "Cargo.toml")); err == nil {
		allSpecs = append(allSpecs, modules2.ParseCargoToml(data)...)
	}

	// Java (pom.xml)
	if data, err := os.ReadFile(filepath.Join(absRoot, "pom.xml")); err == nil {
		allSpecs = append(allSpecs, modules2.ParsePomXML(data)...)
	}

	return allSpecs
}
