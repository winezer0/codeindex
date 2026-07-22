package indexer

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/pkg/excludes"
)

// walkedFile records a single file collected during the walkRepo phase.
type walkedFile struct {
	path      string // absolute path
	lang      string // detected language (empty string means unsupported language, already filtered out)
	size      int64  // file size in bytes
	mtimeNano int64  // file modification time (Unix nanoseconds)
}

// skippedFile records a file skipped due to exceeding MaxFileSize.
type skippedFile struct {
	relPath string
	lang    string
	size    int64
}

// walkResult is the return value of walkRepo.
type walkResult struct {
	files        []walkedFile
	skippedLarge []skippedFile
	skippedBytes int64
}

// walkRepo recursively traverses the absRoot directory, collecting all indexable files and filtering large files and exclusion rules per configuration.
// This function is single-threaded and called only once at the start of IndexCtx.
func (idx *Indexer) walkRepo(absRoot string) (walkResult, error) {
	maxSize := idx.config.MaxFileSize

	// Lazily initialize the exclude rule matcher (only once)
	idx.excludeOnce.Do(func() {
		all := make([]string, 0, len(excludes.Builtin)+len(idx.config.ExcludePatterns))
		all = append(all, excludes.Builtin...)
		all = append(all, idx.config.ExcludePatterns...)
		idx.excludeMatcher = excludes.NewMatcher(all)
	})

	// Lazily initialize the hierarchical ignore file matcher
	idx.dirIgnoreOnce.Do(func() {
		idx.dirIgnoreMatcher = excludes.NewHierarchical(absRoot, ".gortexignore")
	})

	var res walkResult

	err := filepath.WalkDir(absRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			// Skip on access error and continue processing other paths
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
			// File was deleted or unreadable during traversal; skip directly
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

// shouldPruneDir determines whether a directory should be completely skipped (pruned).
// It checks global exclusion rules and hierarchical .gortexignore files.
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

// shouldExclude determines whether a file (non-directory) should be excluded.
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
