package sourcewalk

import (
	"context"
	"os"
	"path/filepath"

	"github.com/winezer0/codeindex/pkg/excludes"
)

// LanguageDetector detects a source language from a path and optional source bytes.
type LanguageDetector interface {
	EffectiveLanguage(path string, src []byte) (string, bool)
}

// WalkedFile records a single indexable file collected during a repository walk.
type WalkedFile struct {
	Path      string
	Language  string
	Size      int64
	MtimeNano int64
}

// SkippedFile records a file skipped due to exceeding MaxFileSize.
type SkippedFile struct {
	RelPath  string
	Language string
	Size     int64
}

// Result is the deterministic output of a repository walk.
type Result struct {
	Files        []WalkedFile
	SkippedLarge []SkippedFile
	SkippedBytes int64
}

// Options configures a repository walk.
type Options struct {
	RootPath        string
	MaxFileSize     int64
	ExclusionPolicy *excludes.Policy
	ExclusionSpec   *excludes.PolicySpec
	Detector        LanguageDetector
}

// Walk recursively traverses a repository and applies language, size, and exclusion filters.
func Walk(scanCtx context.Context, options Options) (Result, error) {
	if scanCtx == nil {
		scanCtx = context.Background()
	}
	if options.ExclusionPolicy == nil {
		spec := excludes.DefaultPolicySpec()
		if options.ExclusionSpec != nil {
			spec = *options.ExclusionSpec
		}
		policy, err := spec.Build(options.RootPath, nil)
		if err != nil {
			return Result{}, err
		}
		options.ExclusionPolicy = policy
	}
	var res Result
	var err error
	err = filepath.WalkDir(options.RootPath, func(path string, d os.DirEntry, err error) error {
		if cancelErr := scanCtx.Err(); cancelErr != nil {
			return cancelErr
		}
		if err != nil {
			// Skip on access error and continue processing other paths
			return nil
		}
		if d.IsDir() {
			excluded, matchErr := options.ExclusionPolicy.Match(path, true)
			if matchErr != nil {
				return matchErr
			}
			if excluded {
				return filepath.SkipDir
			}
			return nil
		}
		if options.Detector == nil {
			return nil
		}
		lang, ok := options.Detector.EffectiveLanguage(path, nil)
		if !ok {
			return nil
		}
		excluded, matchErr := options.ExclusionPolicy.Match(path, false)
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
		if options.MaxFileSize > 0 && info.Size() > options.MaxFileSize {
			rel, _ := filepath.Rel(options.RootPath, path)
			res.SkippedLarge = append(res.SkippedLarge, SkippedFile{
				RelPath:  filepath.ToSlash(rel),
				Language: lang,
				Size:     info.Size(),
			})
			res.SkippedBytes += info.Size()
			return nil
		}
		res.Files = append(res.Files, WalkedFile{
			Path:      path,
			Language:  lang,
			Size:      info.Size(),
			MtimeNano: info.ModTime().UnixNano(),
		})
		return nil
	})
	return res, err
}
