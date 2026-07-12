// Package resolver 提供边解析功能，将未解析的占位符边绑定到实际图节点。
package resolver

import (
	"path/filepath"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// BackwardResolve 处理相对导入和 include 路径的解析。
// 支持 C/C++ include、Python 相对导入、Dart 相对 URI、PHP include 路径。
type BackwardResolve struct {
	cppIncludeDirs  map[string][]string
	cppFallbackDirs []string
}

// NewBackwardResolve 创建 BackwardResolve 实例。
func NewBackwardResolve() *BackwardResolve {
	return &BackwardResolve{
		cppIncludeDirs: make(map[string][]string),
	}
}

// SetCppIncludeDirs 设置 C/C++ 编译指令包含目录。
func (br *BackwardResolve) SetCppIncludeDirs(dirs map[string][]string) {
	br.cppIncludeDirs = dirs
}

// SetCppFallbackDirs 设置 C/C++ 启发式搜索路径。
func (br *BackwardResolve) SetCppFallbackDirs(dirs []string) {
	br.cppFallbackDirs = dirs
}

// Resolve 处理相对导入边，返回被修改的边列表。
func (br *BackwardResolve) Resolve(g graph_store.Store, edges []*basetypes.Edge) []*basetypes.Edge {
	if len(edges) == 0 {
		return nil
	}

	// 构建文件索引
	fileIDs := make(map[string]struct{}, 1024)
	filesByBase := make(map[string][]string, 1024)
	for n := range g.NodesByKind(basetypes.KindFile) {
		if n == nil || n.ID == "" {
			continue
		}
		fileIDs[n.ID] = struct{}{}
		base := n.ID
		if i := strings.LastIndex(n.ID, "/"); i >= 0 {
			base = n.ID[i+1:]
		}
		filesByBase[base] = append(filesByBase[base], n.ID)
	}

	cppStdlibHeaders := standardCppHeaders()
	cppDirsUnion := br.cppDirsUnion()

	var modified []*basetypes.Edge

	for _, e := range edges {
		if e == nil || e.To == "" {
			continue
		}

		var resolved string
		switch {
		case strings.HasPrefix(e.To, "UNRS::pyrel::"):
			path := strings.TrimPrefix(e.To, "UNRS::pyrel::")
			resolved = br.resolvePython(path, fileIDs)
		case strings.HasPrefix(e.To, "UNRS::import::"):
			path := strings.TrimPrefix(e.To, "UNRS::import::")
			lang := br.edgeLanguage(g, e)
			switch lang {
			case "c", "cpp", "objc":
				includeKind := ""
				if e.Meta != nil {
					includeKind, _ = e.Meta["include_kind"].(string)
				}
				if includeKind == "system" {
					if _, isStdlib := cppStdlibHeaders[path]; isStdlib {
						continue
					}
				}
				resolved, _ = br.resolveCInclude(e.From, path, fileIDs, cppDirsUnion, filesByBase)
			case "php":
				if br.isPhpPathInclude(path) {
					resolved = br.resolvePhpInclude(e.From, path, fileIDs, filesByBase)
				}
			}
		case strings.HasPrefix(e.To, "ext::"):
			path := strings.TrimPrefix(e.To, "ext::")
			lang := br.edgeLanguage(g, e)
			if lang == "dart" {
				resolved = br.resolveDart(e.From, path, fileIDs)
			}
		}

		if resolved == "" {
			continue
		}

		e.To = resolved
		modified = append(modified, e)
	}

	return modified
}

func (br *BackwardResolve) resolveCInclude(importingFile, rel string, fileIDs map[string]struct{}, incDirs []string, filesByBase map[string][]string) (string, string) {
	if rel == "" {
		return "", ""
	}
	dir := ""
	if i := strings.LastIndex(importingFile, "/"); i >= 0 {
		dir = importingFile[:i]
	}

	// (1) 同目录相对路径
	for _, cand := range []string{joinRelativePath(dir, rel), joinRelativePath(dir, "./"+rel)} {
		if cand != "" {
			if _, ok := fileIDs[cand]; ok {
				return cand, ""
			}
		}
	}

	// (2) compile_commands.json -I 目录有序探测
	dirs := br.cppIncludeDirs[importingFile]
	if len(dirs) == 0 {
		dirs = incDirs
	}
	for _, idir := range dirs {
		if id := br.cppProbeIncludeDir(fileIDs, idir, rel); id != "" {
			return id, idir
		}
	}

	// (3) 后缀唯一回退
	if strings.Contains(rel, "/") {
		suffix := "/" + rel
		match := ""
		base := rel
		if i := strings.LastIndex(rel, "/"); i >= 0 {
			base = rel[i+1:]
		}
		for _, cand := range filesByBase[base] {
			if cand == rel || strings.HasSuffix(cand, suffix) {
				if match != "" && match != cand {
					return "", ""
				}
				match = cand
			}
		}
		if match != "" {
			return match, ""
		}
	}
	return "", ""
}

func (br *BackwardResolve) resolvePython(stem string, fileIDs map[string]struct{}) string {
	if !strings.Contains(stem, "/") {
		return ""
	}
	for _, cand := range []string{stem + ".py", stem + "/__init__.py"} {
		if _, ok := fileIDs[cand]; ok {
			return cand
		}
	}
	return ""
}

func (br *BackwardResolve) resolveDart(importingFile, uri string, fileIDs map[string]struct{}) string {
	if uri == "" || strings.HasPrefix(uri, "dart:") || strings.HasPrefix(uri, "package:") {
		return ""
	}
	dir := ""
	if i := strings.LastIndex(importingFile, "/"); i >= 0 {
		dir = importingFile[:i]
	}
	target := joinRelativePath(dir, uri)
	if target == "" {
		return ""
	}
	if _, ok := fileIDs[target]; ok {
		return target
	}
	return ""
}

func (br *BackwardResolve) resolvePhpInclude(importingFile, raw string, fileIDs map[string]struct{}, filesByBase map[string][]string) string {
	dir := ""
	if i := strings.LastIndex(importingFile, "/"); i >= 0 {
		dir = importingFile[:i]
	}
	cand := joinRelativePath(dir, raw)
	if _, ok := fileIDs[cand]; ok {
		return cand
	}
	suffix := "/" + raw
	match := ""
	base := raw
	if i := strings.LastIndex(raw, "/"); i >= 0 {
		base = raw[i+1:]
	}
	for _, c := range filesByBase[base] {
		if c == raw || strings.HasSuffix(c, suffix) {
			if match != "" && match != c {
				return ""
			}
			match = c
		}
	}
	return match
}

func (br *BackwardResolve) isPhpPathInclude(raw string) bool {
	return strings.HasSuffix(raw, ".php") ||
		strings.HasPrefix(raw, "./") ||
		strings.HasPrefix(raw, "../") ||
		strings.HasPrefix(raw, "/")
}

func (br *BackwardResolve) cppDirsUnion() []string {
	if len(br.cppIncludeDirs) > 0 {
		seen := map[string]bool{}
		var union []string
		for _, dirs := range br.cppIncludeDirs {
			for _, d := range dirs {
				if !seen[d] {
					seen[d] = true
					union = append(union, d)
				}
			}
		}
		sort.Strings(union)
		return union
	}
	return br.cppFallbackDirs
}

func (br *BackwardResolve) cppProbeIncludeDir(fileIDs map[string]struct{}, incDir, rel string) string {
	cand := filepath.ToSlash(filepath.Join(incDir, rel))
	if _, ok := fileIDs[cand]; ok {
		return cand
	}
	return ""
}

func (br *BackwardResolve) edgeLanguage(g graph_store.Store, e *basetypes.Edge) string {
	if n := g.GetNode(e.From); n != nil {
		return n.Language
	}
	return ""
}

func standardCppHeaders() map[string]struct{} {
	return map[string]struct{}{
		"vector": {}, "string": {}, "map": {}, "set": {}, "list": {},
		"deque": {}, "queue": {}, "stack": {}, "unordered_map": {}, "unordered_set": {},
		"algorithm": {}, "iostream": {}, "fstream": {}, "sstream": {}, "memory": {},
		"functional": {}, "thread": {}, "mutex": {}, "atomic": {}, "condition_variable": {},
		"stdio.h": {}, "stdlib.h": {}, "string.h": {}, "stdint.h": {}, "stdbool.h": {},
		"math.h": {}, "assert.h": {}, "stddef.h": {}, "limits.h": {},
	}
}
