package indexer

import (
	"os"
	"path/filepath"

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

	var excludePolicy *excludes.Policy
	if idx.prectx != nil {
		excludePolicy = idx.prectx.ExclusionPolicy
	}
	if excludePolicy == nil {
		excludedRoots := []string(nil)
		if idx.prectx != nil {
			excludedRoots = idx.prectx.ExcludedRelRoots
		}
		var err error
		excludePolicy, err = excludes.NewPolicy(excludes.PolicyOptions{
			Root:             absRoot,
			Patterns:         idx.config.ExcludePatterns,
			ExcludedRelRoots: excludedRoots,
			ExcludeTests:     idx.config.ExcludeTests,
			UseBuiltinDirs:   true,
			UseBuiltinFiles:  true,
			RespectGitignore: true,
		})
		if err != nil {
			return walkResult{}, err
		}
	}

	var res walkResult
	var err error

	err = filepath.WalkDir(absRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			// Skip on access error and continue processing other paths
			return nil
		}
		if d.IsDir() {
			excluded, matchErr := excludePolicy.Match(path, true)
			if matchErr != nil {
				return matchErr
			}
			if excluded {
				return filepath.SkipDir
			}
			return nil
		}
		lang, ok := idx.effectiveLanguage(path, nil)
		if !ok {
			return nil
		}
		excluded, matchErr := excludePolicy.Match(path, false)
		if matchErr != nil {
			return matchErr
		}
		if excluded {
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
