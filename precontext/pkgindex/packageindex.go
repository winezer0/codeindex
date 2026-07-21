// Package packageindex 提供项目包名索引功能。
//
// PackageIndex 建立逻辑包名到物理目录路径的映射，
// 用于 resolver 层的 import 路径到文件节点精确匹配。
package pkgindex

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/winezer0/parser/basetypes"
)

// PackageMapping 表示单个包名到目录的映射。
type PackageMapping struct {
	PackageName string // 逻辑包名：Go(internal.auth) Java(com.example) TS(src.utils)
	Directory   string // 仓库相对目录路径：internal/auth
	Language    string // 语言标识
}

// PackageIndex 全局包名索引。
// 支持逻辑包名到物理目录的反向查找，
// 用于 import 路径解析时定位目标文件节点。
type PackageIndex struct {
	// byPackage 包名到目录列表（一个包名可能对应多个目录）
	byPackage map[string][]string
	// byDir 目录到包名
	byDir map[string]string
	// modulePath Go module 路径（从 go.mod 提取）
	modulePath string
	// repoRoot 仓库根目录
	repoRoot string
	mu       sync.RWMutex
}

// NewPackageIndex 创建空的包名索引。
func NewPackageIndex() *PackageIndex {
	return &PackageIndex{
		byPackage: make(map[string][]string),
		byDir:     make(map[string]string),
	}
}

// ScanRepo 扫描仓库根目录，构建包名索引。
// 支持 Go/Java/Python/TypeScript/JavaScript。
func (idx *PackageIndex) ScanRepo(repoRoot string) error {
	idx.repoRoot = repoRoot
	idx.byPackage = make(map[string][]string)
	idx.byDir = make(map[string]string)

	// 提取 Go module 路径
	idx.modulePath = idx.scanGoMod(repoRoot)

	// 递归遍历文件系统
	return filepath.WalkDir(repoRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil // 跳过不可访问的路径
		}
		if !d.IsDir() {
			return nil
		}
		rel, relErr := filepath.Rel(repoRoot, path)
		if relErr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		// 跳过隐藏目录和常见非源码目录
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

// scanDir 扫描单个目录，提取包名。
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

// scanGoFile 从 Go 源文件提取包名。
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
		// 遇到非 package 声明则停止（package 必须是第一个有效语句）
		if line != "" {
			break
		}
	}
	return ""
}

// scanJavaFile 从 Java 源文件提取包名。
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
		// 遇到非 package/import 声明则停止
		if line != "" {
			break
		}
	}
	return ""
}

// rustPackageName 根据 Rust 文件路径推导模块名。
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

// scanPackageDeclFile 从带 package/namespace 声明的文件提取包名。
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

// scanCSharpNamespaceFile 从 C# 源文件提取 namespace 声明。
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

// scanGoMod 从 go.mod 提取 module 路径。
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

// addMapping 添加包名到目录映射。
func (idx *PackageIndex) addMapping(pkgName, dir, lang string) {
	idx.mu.Lock()
	defer idx.mu.Unlock()
	// 去重
	for _, d := range idx.byPackage[pkgName] {
		if d == dir {
			return
		}
	}
	idx.byPackage[pkgName] = append(idx.byPackage[pkgName], dir)
	idx.byDir[dir] = pkgName
}

// dirToPkg 将目录路径转换为点号分隔的包名。
func (idx *PackageIndex) dirToPkg(dir string) string {
	if dir == "." || dir == "" {
		return ""
	}
	dir = filepath.ToSlash(dir)
	dir = strings.TrimPrefix(dir, "./")
	dir = strings.TrimLeft(dir, "/")
	return strings.ReplaceAll(dir, "/", ".")
}

// Resolve 尝试将导入路径解析为最匹配的目录。
// callerDir 是调用方的仓库相对目录。
// importPath 是被导入的路径（可能是绝对导入路径或相对路径）。
func (idx *PackageIndex) Resolve(callerDir, importPath string) (dir string, ok bool) {
	idx.mu.RLock()
	defer idx.mu.RUnlock()

	// 1. 相对路径直接解析
	if strings.HasPrefix(importPath, "./") || strings.HasPrefix(importPath, "../") {
		resolved := filepath.ToSlash(filepath.Join(callerDir, importPath))
		if _, exists := idx.byDir[resolved]; exists {
			return resolved, true
		}
		// 尝试匹配子目录
		for d := range idx.byDir {
			if strings.HasPrefix(d, resolved) {
				return d, true
			}
		}
		return "", false
	}

	// 2. Go module 路径匹配：modulePath + 后缀
	if idx.modulePath != "" {
		if importPath == idx.modulePath {
			return ".", true
		}
		if strings.HasPrefix(importPath, idx.modulePath+"/") {
			suffix := strings.TrimPrefix(importPath, idx.modulePath+"/")
			// 精确匹配
			if _, exists := idx.byDir[suffix]; exists {
				return suffix, true
			}
			// 前缀匹配（匹配最长前缀）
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

	// 3. 包名精确匹配
	importCandidates := normalizeImportPackageNames(importPath)
	for _, candidate := range importCandidates {
		if dirs, exists := idx.byPackage[candidate]; exists && len(dirs) > 0 {
			// 优先同目录
			for _, d := range dirs {
				if d == callerDir {
					return d, true
				}
			}
			// 其次返回第一个
			return dirs[0], true
		}
	}

	// 4. 包名后缀匹配（如 "service" 匹配 "com.example.service"）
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

// normalizeImportPackageNames 生成跨语言导入包名候选。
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

// Packages 返回所有已索引的包名（排序后）。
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

// ModulePath 返回 Go module 路径（如果有）。
func (idx *PackageIndex) ModulePath() string {
	return idx.modulePath
}

// DirToPackage 反向查询：目录到包名。
func (idx *PackageIndex) DirToPackage(dir string) (string, bool) {
	idx.mu.RLock()
	defer idx.mu.RUnlock()
	pkg, ok := idx.byDir[dir]
	return pkg, ok
}

// PackageToDirs 正向查询：包名到目录列表。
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
