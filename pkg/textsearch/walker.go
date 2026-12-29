package textsearch

import (
	"context"
	"errors"
	"io/fs"
	"os"
	pathpkg "path"
	"path/filepath"
	"sort"
	"strings"
)

type sourceFile struct {
	absolute  string
	relative  string
	size      int64
	sizeKnown bool
	digest    string
}

// discoverFiles safely enumerates bounded regular files.
func discoverFiles(ctx context.Context, plan Plan, patterns []compiledPattern) ([]sourceFile, Diagnostics, error) {
	root, target, err := resolveRoots(plan.Root, plan.Path)
	if err != nil {
		return nil, Diagnostics{}, err
	}
	router := newPatternRouter(patterns)
	if len(plan.Files) > 0 {
		files, skipped, filesErr := plannedFiles(root, plan)
		if filesErr != nil {
			return nil, Diagnostics{}, filesErr
		}
		files, diagnostics, budgetErr := applyDiscoveryBudgets(files, plan, router, Diagnostics{SkippedFiles: skipped})
		return files, diagnostics, budgetErr
	}
	excluded := make(map[string]bool, len(plan.Policy.ExcludedDirs))
	for _, name := range plan.Policy.ExcludedDirs {
		excluded[name] = true
	}
	files := make([]sourceFile, 0)
	diagnostics := Diagnostics{}
	err = filepath.WalkDir(target, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.IsDir() {
			if path != target && excluded[entry.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if plan.Policy.SkipSymlinks && entry.Type()&os.ModeSymlink != 0 {
			diagnostics.SkippedFiles++
			return nil
		}
		relative, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return relErr
		}
		resultPath := filepath.ToSlash(relative)
		if plan.Policy.Glob != "" {
			queryRelative, queryErr := filepath.Rel(target, path)
			if queryErr != nil {
				return queryErr
			}
			if queryRelative == "." {
				queryRelative = filepath.Base(path)
			}
			matched, matchErr := matchesGlob(plan.Policy.Glob, filepath.ToSlash(queryRelative))
			if matchErr != nil {
				return matchErr
			}
			if !matched {
				diagnostics.SkippedFiles++
				return nil
			}
		}
		info, infoErr := entry.Info()
		if infoErr != nil {
			return infoErr
		}
		if !info.Mode().IsRegular() {
			diagnostics.SkippedFiles++
			return nil
		}
		applicable := router.applicable(resultPath)
		if len(applicable) == 0 {
			diagnostics.SkippedFiles++
			return nil
		}
		if info.Size() > plan.Budget.MaxFileBytes {
			diagnostics.SkippedFiles++
			if plan.Errors == ErrorPartial {
				diagnostics.Issues = append(diagnostics.Issues, Issue{Code: IssueFileTooLarge, FilePath: resultPath, PatternIDs: patternIDs(applicable), Reason: "file exceeds size limit"})
			}
			return nil
		}
		rootRelative, relErr := filepath.Rel(root, path)
		if relErr != nil || rootRelative == ".." || strings.HasPrefix(rootRelative, ".."+string(filepath.Separator)) {
			return errors.New("textsearch: path outside root")
		}
		if len(files) >= plan.Budget.MaxFiles {
			diagnostics.Truncated = true
			diagnostics.Reasons = append(diagnostics.Reasons, ReasonMaxFiles)
			return fs.SkipAll
		}
		files = append(files, sourceFile{absolute: path, relative: resultPath, size: info.Size(), sizeKnown: true})
		return nil
	})
	if err != nil {
		return nil, diagnostics, err
	}
	sort.Slice(files, func(i, j int) bool { return files[i].relative < files[j].relative })
	return applyDiscoveryBudgets(files, plan, router, diagnostics)
}

func matchesGlob(pattern, relative string) (bool, error) {
	pattern = filepath.ToSlash(pattern)
	if strings.Contains(pattern, "/") {
		return pathpkg.Match(pattern, relative)
	}
	return pathpkg.Match(pattern, pathpkg.Base(relative))
}

func applyDiscoveryBudgets(files []sourceFile, plan Plan, router patternRouter, diagnostics Diagnostics) ([]sourceFile, Diagnostics, error) {
	bounded := make([]sourceFile, 0, min(len(files), plan.Budget.MaxFiles))
	var total int64
	var checks int64
	for _, file := range files {
		applicable := router.applicable(file.relative)
		if len(applicable) == 0 {
			diagnostics.SkippedFiles++
			continue
		}
		if !file.sizeKnown {
			info, err := os.Stat(file.absolute)
			if err != nil {
				if plan.Errors == ErrorStrict {
					return nil, diagnostics, err
				}
				diagnostics.FailedFiles++
				diagnostics.Issues = append(diagnostics.Issues, Issue{Code: IssueReadFailed, FilePath: file.relative, PatternIDs: patternIDs(applicable), Reason: err.Error()})
				continue
			}
			file.size, file.sizeKnown = info.Size(), true
		}
		if file.size > plan.Budget.MaxFileBytes {
			diagnostics.SkippedFiles++
			if plan.Errors == ErrorPartial {
				diagnostics.Issues = append(diagnostics.Issues, Issue{Code: IssueFileTooLarge, FilePath: file.relative, PatternIDs: patternIDs(applicable), Reason: "file exceeds size limit"})
			}
			continue
		}
		if len(bounded) >= plan.Budget.MaxFiles {
			diagnostics.Truncated = true
			diagnostics.Reasons = append(diagnostics.Reasons, ReasonMaxFiles)
			break
		}
		if checks+int64(len(applicable)) > plan.Budget.MaxPatternChecks {
			diagnostics.Truncated = true
			diagnostics.Reasons = append(diagnostics.Reasons, ReasonMaxPatternChecks)
			break
		}
		if plan.Budget.MaxTotalBytes > 0 && file.size > 0 && total+file.size > plan.Budget.MaxTotalBytes {
			diagnostics.Truncated = true
			diagnostics.Reasons = append(diagnostics.Reasons, ReasonMaxTotalBytes)
			break
		}
		bounded = append(bounded, file)
		total += file.size
		checks += int64(len(applicable))
	}
	return bounded, diagnostics, nil
}

func patternIDs(patterns []compiledPattern) []string {
	ids := make([]string, len(patterns))
	for index, pattern := range patterns {
		ids[index] = pattern.source.ID
	}
	return ids
}

// plannedFiles converts caller-frozen inputs without rediscovering the tree.
func plannedFiles(root string, plan Plan) ([]sourceFile, int, error) {
	files := make([]sourceFile, 0, len(plan.Files))
	skipped := 0
	for _, file := range plan.Files {
		relative := filepath.ToSlash(filepath.Clean(file.Path))
		if filepath.IsAbs(file.Path) || relative == ".." || strings.HasPrefix(relative, "../") {
			return nil, skipped, errors.New("textsearch: planned file outside root")
		}
		absolute := filepath.Join(root, filepath.FromSlash(relative))
		if resolved, resolveErr := filepath.EvalSymlinks(absolute); resolveErr == nil {
			rel, relErr := filepath.Rel(root, resolved)
			if relErr != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				return nil, skipped, errors.New("textsearch: planned file outside root")
			}
			if plan.Policy.SkipSymlinks && filepath.Clean(resolved) != filepath.Clean(absolute) {
				skipped++
				continue
			}
			absolute = resolved
		}
		files = append(files, sourceFile{absolute: absolute, relative: relative, size: file.Size, digest: file.Digest})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].relative < files[j].relative })
	return files, skipped, nil
}

// resolveRoots canonicalizes root and ensures the requested path stays inside it.
func resolveRoots(root, requestPath string) (string, string, error) {
	absolute, err := filepath.Abs(root)
	if err != nil {
		return "", "", err
	}
	resolvedRoot, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return "", "", err
	}
	target := resolvedRoot
	if strings.TrimSpace(requestPath) != "" {
		if filepath.IsAbs(requestPath) {
			target = filepath.Clean(requestPath)
		} else {
			target = filepath.Join(resolvedRoot, requestPath)
		}
	}
	resolvedTarget, err := filepath.EvalSymlinks(target)
	if err != nil {
		return "", "", err
	}
	relative, err := filepath.Rel(resolvedRoot, resolvedTarget)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", "", errors.New("textsearch: path outside root")
	}
	return resolvedRoot, resolvedTarget, nil
}
