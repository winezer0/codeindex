// Package packageindex provides project package name indexing.
//
// PackageIndex builds a mapping from logical package names to physical directory paths,
// used for precise import-path-to-file-node matching in the resolver layer.
package pkgindex

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/winezer0/parser/basetypes"
)

// PackageMapping represents a single package-name-to-directory mapping.
type PackageMapping struct {
	PackageName string // Logical package name: Go(internal.auth) Java(com.example) TS(src.utils)
	Directory   string // Repository-relative directory path: internal/auth
	Language    string // Language identifier
}

// PackageIndex is the global package name index.
// Supports reverse lookup from logical package name to physical directory,
// used to locate target file nodes during import path resolution.
type PackageIndex struct {
	// byPackage maps package name to directory list (one package name may map to multiple directories)
	byPackage map[string][]string
	// byDir maps directory to package name
	byDir map[string]string
	// modulePath is the Go module path (extracted from go.mod)
	modulePath string
	// repoRoot is the repository root directory
	repoRoot string
	mu       sync.RWMutex
}

// NewPackageIndex creates an empty package name index.
func NewPackageIndex() *PackageIndex {
	return &PackageIndex{
		byPackage: make(map[string][]string),
		byDir:     make(map[string]string),
	}
}

// ScanRepo scans the repository root directory and builds the package name index.
// Supports Go/Java/Python/TypeScript/JavaScript.
func (idx *PackageIndex) ScanRepo(repoRoot string) error {
	idx.repoRoot = repoRoot
	idx.byPackage = make(map[string][]string)
	idx.byDir = make(map[string]string)

	// Extract Go module path
	idx.modulePath = idx.scanGoMod(repoRoot)

	// Walk the filesystem recursively
	return filepath.WalkDir(repoRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil // Skip inaccessible paths
		}
		if !d.IsDir() {
			return nil
		}
		rel, relErr := filepath.Rel(repoRoot, path)
		if relErr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		// Skip hidden directories and common non-source directories
		base := filepath.Base(rel)
		if strings.HasPrefix(base, ".") && rel != "." {
			return filepath.SkipDir
		}
		switch base {
		case "vendor", "node_modules", "dist", "build", ".git", ".idea":
			return filepath.SkipDir
		}
		idx.scanDir(path, rel)
		return nil
	})
}

// scanDir scans a single directory and extracts package names.
func (idx *PackageIndex) scanDir(absDir, relDir string) {
	entries, err := os.ReadDir(absDir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		ext := filepath.Ext(name)
		pkgName := ""
		lang := ""
		switch ext {
		case ".go":
			if strings.HasSuffix(name, "_test.go") {
				continue
			}
			pkgName = idx.scanGoFile(filepath.Join(absDir, name))
			lang = "go"
		case ".java":
			pkgName = idx.scanJavaFile(filepath.Join(absDir, name))
			lang = "java"
		case ".py":
			pkgName = idx.dirToPkg(relDir)
			lang = "python"
		case ".rs":
			pkgName = idx.rustPackageName(relDir, name)
			lang = "rust"
		case ".kt", ".kts":
			pkgName = scanPackageDeclFile(filepath.Join(absDir, name), "package ", "")
			lang = "kotlin"
		case ".php":
			pkgName = scanPackageDeclFile(filepath.Join(absDir, name), "namespace ", ";")
			lang = "php"
		case ".cs":
			pkgName = scanCSharpNamespaceFile(filepath.Join(absDir, name))
			lang = "csharp"
		case ".c", ".h", ".cc", ".hh", ".cpp", ".hpp", ".cxx", ".hxx":
			pkgName = idx.cIncludePackageName(relDir, name)
			lang = "cpp"
		case ".ts", ".tsx", ".js", ".jsx":
			pkgName = idx.dirToPkg(relDir)
			lang = "typescript"
		}
		if pkgName == "" {
			continue
		}
		idx.addMapping(pkgName, relDir, lang)
	}
}

// scanGoFile extracts the package name from a Go source file.
func (idx *PackageIndex) scanGoFile(path string) string {
	src, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	lines := strings.Split(string(src), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "//") {
			continue
		}
		if strings.HasPrefix(line, "package ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "package "))
		}
		// Stop at non-package declarations (package must be the first meaningful statement)
		if line != "" {
			break
		}
	}
	return ""
}

// scanJavaFile extracts the package name from a Java source file.
func (idx *PackageIndex) scanJavaFile(path string) string {
	src, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	lines := strings.Split(string(src), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "//") || strings.HasPrefix(line, "import ") {
			continue
		}
		if strings.HasPrefix(line, "package ") {
			pkg := strings.TrimSpace(strings.TrimPrefix(line, "package "))
			return strings.TrimSuffix(pkg, ";")
		}
		// Stop at non-package/import declarations
		if line != "" {
			break
		}
	}
	return ""
}

// rustPackageName derives a module name from the Rust file path.
func (idx *PackageIndex) rustPackageName(relDir, fileName string) string {
	base := strings.TrimSuffix(fileName, filepath.Ext(fileName))
	switch base {
	case "lib", "main", "mod":
		return idx.dirToPkg(relDir)
	default:
		pkg := idx.dirToPkg(filepath.ToSlash(filepath.Join(relDir, base)))
		return strings.TrimPrefix(pkg, "src.")
	}
}

// scanPackageDeclFile extracts the package name from a file with package/namespace declarations.
func scanPackageDeclFile(path, prefix, suffix string) string {
	src, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(src), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "//") || strings.HasPrefix(line, "#") || line == "<?php" {
			continue
		}
		if !strings.HasPrefix(line, prefix) {
			continue
		}
		pkg := strings.TrimSpace(strings.TrimPrefix(line, prefix))
		if suffix != "" {
			pkg = strings.TrimSuffix(pkg, suffix)
		}
		pkg = strings.TrimSuffix(pkg, ";")
		pkg = strings.TrimSpace(pkg)
		return strings.ReplaceAll(pkg, "\\", ".")
	}
	return ""
}

// scanCSharpNamespaceFile extracts the namespace declaration from a C# source file.
func scanCSharpNamespaceFile(path string) string {
	src, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(src), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "//") || strings.HasPrefix(line, "using ") {
			continue
		}
		if !strings.HasPrefix(line, "namespace ") {
			continue
		}
		ns := strings.TrimSpace(strings.TrimPrefix(line, "namespace "))
		ns = strings.TrimSuffix(ns, "{")
		ns = strings.TrimSuffix(ns, ";")
		return strings.TrimSpace(ns)
	}
	return ""
}

// scanGoMod extracts the module path from go.mod.
func (idx *PackageIndex) scanGoMod(repoRoot string) string {
	data, err := os.ReadFile(filepath.Join(repoRoot, "go.mod"))
	if err != nil {
		return ""
	}
	lines := strings.Split(string(data), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "module ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "module "))
		}
	}
	return ""
}

// addMapping adds a package-name-to-directory mapping.
func (idx *PackageIndex) addMapping(pkgName, dir, lang string) {
	idx.mu.Lock()
	defer idx.mu.Unlock()
	// Deduplicate
	for _, d := range idx.byPackage[pkgName] {
		if d == dir {
			return
		}
	}
	idx.byPackage[pkgName] = append(idx.byPackage[pkgName], dir)
	idx.byDir[dir] = pkgName
}

// dirToPkg converts a directory path to a dot-separated package name.
func (idx *PackageIndex) dirToPkg(dir string) string {
	if dir == "." || dir == "" {
		return ""
	}
	dir = filepath.ToSlash(dir)
	dir = strings.TrimPrefix(dir, "./")
	dir = strings.TrimLeft(dir, "/")
	return strings.ReplaceAll(dir, "/", ".")
}

// Resolve attempts to resolve an import path to the best-matching directory.
// callerDir is the caller's repository-relative directory.
// importPath is the imported path (may be an absolute import path or a relative path).
func (idx *PackageIndex) Resolve(callerDir, importPath string) (dir string, ok bool) {
	idx.mu.RLock()
	defer idx.mu.RUnlock()

	// 1. Resolve relative paths directly
	if strings.HasPrefix(importPath, "./") || strings.HasPrefix(importPath, "../") {
		resolved := filepath.ToSlash(filepath.Join(callerDir, importPath))
		if _, exists := idx.byDir[resolved]; exists {
			return resolved, true
		}
		// Try matching subdirectories
		for d := range idx.byDir {
			if strings.HasPrefix(d, resolved) {
				return d, true
			}
		}
		return "", false
	}

	// 2. Go module path matching: modulePath + suffix
	if idx.modulePath != "" {
		if importPath == idx.modulePath {
			return ".", true
		}
		if strings.HasPrefix(importPath, idx.modulePath+"/") {
			suffix := strings.TrimPrefix(importPath, idx.modulePath+"/")
			// Exact match
			if _, exists := idx.byDir[suffix]; exists {
				return suffix, true
			}
			// Prefix match (longest prefix wins)
			bestDir := ""
			for d := range idx.byDir {
				if strings.HasPrefix(suffix, d) && len(d) > len(bestDir) {
					bestDir = d
				}
			}
			if bestDir != "" {
				return bestDir, true
			}
		}
	}

	// 3. Exact package name match
	importCandidates := normalizeImportPackageNames(importPath)
	for _, candidate := range importCandidates {
		if dirs, exists := idx.byPackage[candidate]; exists && len(dirs) > 0 {
			// Prefer same directory
			for _, d := range dirs {
				if d == callerDir {
					return d, true
				}
			}
			// Otherwise return the first match
			return dirs[0], true
		}
	}

	// 4. Package name suffix match (e.g. "service" matches "com.example.service")
	bestPkg := ""
	for pkg := range idx.byPackage {
		for _, candidate := range importCandidates {
			if strings.HasSuffix(pkg, "."+candidate) || pkg == candidate {
				if len(pkg) > len(bestPkg) {
					bestPkg = pkg
				}
			}
		}
	}
	if bestPkg != "" && len(idx.byPackage[bestPkg]) > 0 {
		return idx.byPackage[bestPkg][0], true
	}

	return "", false
}

// normalizeImportPackageNames generates cross-language import package name candidates.
func normalizeImportPackageNames(importPath string) []string {
	seen := make(map[string]struct{})
	candidates := make([]string, 0, 4)
	add := func(value string) {
		value = strings.TrimSpace(value)
		value = strings.Trim(value, "\"'`")
		value = strings.TrimSuffix(value, ";")
		if value == "" {
			return
		}
		if _, ok := seen[value]; ok {
			return
		}
		seen[value] = struct{}{}
		candidates = append(candidates, value)
	}

	add(importPath)
	normalized := strings.ReplaceAll(importPath, "\\", ".")
	normalized = strings.TrimPrefix(normalized, "using ")
	normalized = strings.ReplaceAll(normalized, "::", ".")
	normalized = strings.ReplaceAll(normalized, "/", ".")
	normalized = strings.Trim(normalized, ".")
	add(normalized)
	add(trimCIncludeExt(normalized))

	for _, prefix := range []string{"crate.", "self.", "super."} {
		add(strings.TrimPrefix(normalized, prefix))
	}
	return candidates
}

// Packages returns all indexed package names (sorted).
func (idx *PackageIndex) Packages() []string {
	idx.mu.RLock()
	defer idx.mu.RUnlock()
	pkgs := make([]string, 0, len(idx.byPackage))
	for p := range idx.byPackage {
		pkgs = append(pkgs, p)
	}
	sort.Strings(pkgs)
	return pkgs
}

// ModulePath returns the Go module path (if any).
func (idx *PackageIndex) ModulePath() string {
	return idx.modulePath
}

// DirToPackage reverse lookup: directory to package name.
func (idx *PackageIndex) DirToPackage(dir string) (string, bool) {
	idx.mu.RLock()
	defer idx.mu.RUnlock()
	pkg, ok := idx.byDir[dir]
	return pkg, ok
}

// PackageToDirs forward lookup: package name to directory list.
func (idx *PackageIndex) PackageToDirs(pkg string) []string {
	idx.mu.RLock()
	defer idx.mu.RUnlock()
	dirs := idx.byPackage[pkg]
	out := make([]string, len(dirs))
	copy(out, dirs)
	return out
}

// Ensure basetypes is referenced.
var _ = basetypes.LanguageGo
