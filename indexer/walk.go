package indexer

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/pkg/excludes"
)

// walkedFile 记录 walkRepo 阶段收集到的单个文件信息。
type walkedFile struct {
	path      string // 绝对路径
	lang      string // 检测到的语言（空字符串表示不支持的语言，已过滤）
	size      int64  // 文件字节大小
	mtimeNano int64  // 文件修改时间（Unix 纳秒）
}

// skippedFile 记录因超过 MaxFileSize 而被跳过的文件。
type skippedFile struct {
	relPath string
	lang    string
	size    int64
}

// walkResult 是 walkRepo 的返回值。
type walkResult struct {
	files        []walkedFile
	skippedLarge []skippedFile
	skippedBytes int64
}

// walkRepo 递归遍历 absRoot 目录，收集所有可索引文件，根据配置过滤大文件和排除规则。
// 该函数是单线程的，仅在 IndexCtx 开始时调用一次。
func (idx *Indexer) walkRepo(absRoot string) (walkResult, error) {
	maxSize := idx.config.MaxFileSize

	// 按需初始化排除规则 matcher（仅初始化一次）
	idx.excludeOnce.Do(func() {
		all := make([]string, 0, len(excludes.Builtin)+len(idx.config.ExcludePatterns))
		all = append(all, excludes.Builtin...)
		all = append(all, idx.config.ExcludePatterns...)
		idx.excludeMatcher = excludes.NewMatcher(all)
	})

	// 按需初始化层级 ignore 文件 matcher
	idx.dirIgnoreOnce.Do(func() {
		idx.dirIgnoreMatcher = excludes.NewHierarchical(absRoot, ".gortexignore")
	})

	var res walkResult

	err := filepath.WalkDir(absRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			// 遇到访问错误时跳过，继续处理其他路径
			return nil
		}
		if d.IsDir() {
			if idx.shouldPruneDir(path, absRoot) {
				return filepath.SkipDir
			}
			return nil
		}
		lang, ok := idx.effectiveLanguage(path, nil)
		if !ok {
			return nil
		}
		if idx.shouldExclude(path, absRoot, false) {
			return nil
		}
		info, statErr := d.Info()
		if statErr != nil {
			// 文件在遍历时被删除或无法读取，直接跳过
			return nil
		}
		if maxSize > 0 && info.Size() > maxSize {
			rel, _ := filepath.Rel(absRoot, path)
			res.skippedLarge = append(res.skippedLarge, skippedFile{
				relPath: filepath.ToSlash(rel),
				lang:    lang,
				size:    info.Size(),
			})
			res.skippedBytes += info.Size()
			return nil
		}
		res.files = append(res.files, walkedFile{
			path:      path,
			lang:      lang,
			size:      info.Size(),
			mtimeNano: info.ModTime().UnixNano(),
		})
		return nil
	})
	return res, err
}

// shouldPruneDir 判断目录是否应该被完全跳过（剪枝）。
// 它检查全局排除规则和层级 .gortexignore 文件。
func (idx *Indexer) shouldPruneDir(absPath, absRoot string) bool {
	if idx.matchPrecontextExcludedRoot(absPath, absRoot) {
		return true
	}
	if idx.excludeMatcher != nil && idx.excludeMatcher.MatchAbsDir(absPath, absRoot, true) {
		return true
	}
	if idx.dirIgnoreMatcher != nil && idx.dirIgnoreMatcher.Match(absPath, true) {
		return true
	}
	return false
}

// shouldExclude 判断文件（非目录）是否应该被排除。
func (idx *Indexer) shouldExclude(absPath, absRoot string, isDir bool) bool {
	if idx.matchPrecontextExcludedRoot(absPath, absRoot) {
		return true
	}
	if idx.excludeMatcher != nil && idx.excludeMatcher.MatchAbsDir(absPath, absRoot, isDir) {
		return true
	}
	if idx.dirIgnoreMatcher != nil && idx.dirIgnoreMatcher.Match(absPath, isDir) {
		return true
	}
	return false
}

func (idx *Indexer) matchPrecontextExcludedRoot(absPath, absRoot string) bool {
	if idx == nil || idx.prectx == nil || len(idx.prectx.ExcludedRelRoots) == 0 {
		return false
	}
	rel, err := filepath.Rel(absRoot, absPath)
	if err != nil {
		return false
	}
	rel = filepath.ToSlash(rel)
	for _, excluded := range idx.prectx.ExcludedRelRoots {
		excluded = strings.Trim(filepath.ToSlash(excluded), "/")
		if excluded != "" && (rel == excluded || strings.HasPrefix(rel, excluded+"/")) {
			return true
		}
	}
	return false
}
