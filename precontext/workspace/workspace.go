package workspace

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Package manager workspace refers to a project organization where the root
// configuration file declares a series of sub-member packages. This concept
// is independent of WorkspaceID (used for repo grouping) and cross-repo
// association edges in this project.
//
// Currently supports workspace resolution for three ecosystems:
//
//  1. npm / yarn: root package.json declares members via the workspaces array;
//     also compatible with Yarn's object form { "workspaces": { "packages": [...] } }.
//     Entries support glob patterns or plain directory paths.
//  2. pnpm: the top-level packages list in pnpm-workspace.yaml defines members.
//  3. Cargo (Rust): root Cargo.toml declares member packages under [workspace].members,
//     with an optional exclude list. Entries also support glob patterns.
//
// Detection first identifies the workspace root configuration; ResolveMembers
// then expands globs against the filesystem to resolve real member manifest paths.
// WorkspaceEcosystem identifies the package manager type for a workspace root.
// The string also serves as the namespace prefix for the virtual root node's
// unique identifier.
type WorkspaceEcosystem string

const (
	// WorkspaceNPM covers both npm and yarn workspaces.
	// Both rely on the workspaces field in package.json with identical glob rules,
	// so they share a single identifier.
	WorkspaceNPM   WorkspaceEcosystem = "npm"
	WorkspacePnpm  WorkspaceEcosystem = "pnpm"
	WorkspaceCargo WorkspaceEcosystem = "cargo"
)

// WorkspaceManifest holds the recognized package-manager workspace root info:
// the ecosystem type, the root config file's relative path, and the raw member
// patterns. Patterns are read verbatim here; globs are NOT expanded — call
// ResolveMembers to resolve them.
type WorkspaceManifest struct {
	Ecosystem WorkspaceEcosystem
	// ManifestPath is the repo-relative path of the workspace root config file,
	// e.g. package.json, pnpm-workspace.yaml, or Cargo.toml.
	ManifestPath string
	// Patterns are the member matching rules declared by the workspace, supporting
	// glob patterns (e.g. packages/*) or plain directory paths (e.g. apps/web).
	Patterns []string
	// Exclude lists member rules to omit. Only Cargo's [workspace] exclude
	// populates this field; npm and pnpm have no exclude mechanism, so it stays
	// empty for them.
	Exclude []string
}

// WorkspaceMember represents a resolved workspace sub-member.
// It stores the member's manifest repo-relative path (the file node the
// membership edge points to) and the member directory's repo-relative path.
type WorkspaceMember struct {
	// ManifestPath is the repo-relative path of the member's manifest file.
	// npm/pnpm use package.json; Cargo uses Cargo.toml.
	ManifestPath string
	// Dir is the repo-relative path of the member's directory.
	Dir string
}

// memberManifestName returns the manifest filename for a member directory
// based on the workspace ecosystem type.
func memberManifestName(eco WorkspaceEcosystem) string {
	if eco == WorkspaceCargo {
		return "Cargo.toml"
	}
	return "package.json"
}

// Detect scans the repo root for package-manager workspace configurations
// in order: npm/yarn → pnpm → Cargo. It returns the first match, or nil if
// the repo is not a workspace root. Most repos use a single package manager,
// so the search stops at the first hit.
// repoRoot is an absolute filesystem path.
func Detect(ctx context.Context, repoRoot string) (*WorkspaceManifest, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if repoRoot == "" {
		return nil, nil
	}
	// npm / yarn — root package.json with a "workspaces" field.
	if src, err := os.ReadFile(filepath.Join(repoRoot, "package.json")); err == nil {
		if pats := ParsePackageJSONWorkspaces(src); len(pats) > 0 {
			return &WorkspaceManifest{
				Ecosystem:    WorkspaceNPM,
				ManifestPath: "package.json",
				Patterns:     pats,
			}, nil
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// pnpm — pnpm-workspace.yaml with a `packages:` list.
	if src, err := os.ReadFile(filepath.Join(repoRoot, "pnpm-workspace.yaml")); err == nil {
		if pats := ParsePnpmWorkspaceYAML(src); len(pats) > 0 {
			return &WorkspaceManifest{
				Ecosystem:    WorkspacePnpm,
				ManifestPath: "pnpm-workspace.yaml",
				Patterns:     pats,
			}, nil
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// Cargo — root Cargo.toml with a `[workspace]` table.
	if src, err := os.ReadFile(filepath.Join(repoRoot, "Cargo.toml")); err == nil {
		if members, exclude := ParseCargoWorkspace(src); len(members) > 0 {
			return &WorkspaceManifest{
				Ecosystem:    WorkspaceCargo,
				ManifestPath: "Cargo.toml",
				Patterns:     members,
				Exclude:      exclude,
			}, nil
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return nil, nil
}

// ResolveMembers expands the workspace patterns against the filesystem.
// repoRoot is the repo's absolute path. It finds directories that both match
// a member pattern and contain the ecosystem's manifest file, then wraps them
// as WorkspaceMember values. Supports globs (e.g. packages/*) and plain
// directory paths; directories matching an exclude rule are skipped.
//
// The workspace root itself is never returned as a member — even if explicitly
// listed, it is skipped when nodes and edges are produced. Results are sorted
// by manifest path for deterministic output across runs.
func ResolveMembers(ctx context.Context, repoRoot string, m *WorkspaceManifest) ([]WorkspaceMember, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if repoRoot == "" || m == nil {
		return nil, nil
	}
	manifestName := memberManifestName(m.Ecosystem)
	excluded := make(map[string]struct{})
	for _, pat := range m.Exclude {
		dirs, err := expandMemberPattern(ctx, repoRoot, pat)
		if err != nil {
			return nil, err
		}
		for _, dir := range dirs {
			excluded[dir] = struct{}{}
		}
	}
	seen := make(map[string]struct{})
	var members []WorkspaceMember
	for _, pat := range m.Patterns {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		dirs, err := expandMemberPattern(ctx, repoRoot, pat)
		if err != nil {
			return nil, err
		}
		for _, dir := range dirs {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if _, skip := excluded[dir]; skip {
				continue
			}
			// The root manifest's own directory (".") is the workspace
			// root, not a member of itself.
			if dir == "." {
				continue
			}
			if _, dup := seen[dir]; dup {
				continue
			}
			manifestRel := filepath.ToSlash(filepath.Join(dir, manifestName))
			// A member directory only counts when it carries the
			// ecosystem's manifest — a `packages/*` glob can match
			// non-package directories (docs, fixtures) that should
			// not become graph members.
			if !fileExists(filepath.Join(repoRoot, filepath.FromSlash(manifestRel))) {
				continue
			}
			seen[dir] = struct{}{}
			members = append(members, WorkspaceMember{
				ManifestPath: manifestRel,
				Dir:          dir,
			})
		}
	}
	sort.Slice(members, func(i, j int) bool {
		return members[i].ManifestPath < members[j].ManifestPath
	})
	return members, nil
}

// expandMemberPattern resolves a single member pattern to matching
// repo-relative directory paths. Plain paths are treated as literal
// directories; patterns containing *, ?, or [ are expanded via filesystem
// glob. Only directories are returned. Paths use forward slashes and are
// repo-relative; the root directory is represented as ".".
func expandMemberPattern(ctx context.Context, repoRoot, pattern string) ([]string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	pattern = strings.TrimSpace(pattern)
	if pattern == "" {
		return nil, nil
	}
	// Normalise to forward slashes and strip a trailing slash so
	// `packages/` and `packages` behave identically.
	pattern = strings.TrimSuffix(filepath.ToSlash(pattern), "/")
	if pattern == "" || pattern == "." {
		return []string{"."}, nil
	}
	if !strings.ContainsAny(pattern, "*?[") {
		// Literal directory path.
		abs := filepath.Join(repoRoot, filepath.FromSlash(pattern))
		if dirExists(abs) {
			return []string{pattern}, nil
		}
		return nil, nil
	}
	// Glob pattern — expand against the filesystem.
	matches, err := filepath.Glob(filepath.Join(repoRoot, filepath.FromSlash(pattern)))
	if err != nil {
		return nil, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var dirs []string
	for _, abs := range matches {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !dirExists(abs) {
			continue
		}
		rel, err := filepath.Rel(repoRoot, abs)
		if err != nil {
			continue
		}
		dirs = append(dirs, filepath.ToSlash(rel))
	}
	sort.Strings(dirs)
	return dirs, nil
}

// WorkspaceRootNodeID builds the canonical unique ID for a workspace root node.
// It uses pkgws:: as the virtual namespace prefix, consistent with the
// existing module:: and ext:: conventions. Combining the ecosystem type with
// the repo-relative root directory distinguishes nested workspaces within the
// same repo (e.g. a Cargo workspace nested inside an npm workspace).
func WorkspaceRootNodeID(eco WorkspaceEcosystem, rootDir string) string {
	rootDir = filepath.ToSlash(strings.TrimSpace(rootDir))
	if rootDir == "" {
		rootDir = "."
	}
	return "pkgws::" + string(eco) + ":" + rootDir
}
func cleanPatterns(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, 0, len(in))
	for _, p := range in {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// unquoteYAMLScalar strips matching surrounding single or double quotes from
// a YAML scalar value. Values without quotes are returned unchanged.
func unquoteYAMLScalar(s string) string {
	if len(s) >= 2 {
		if (s[0] == '\'' && s[len(s)-1] == '\'') || (s[0] == '"' && s[len(s)-1] == '"') {
			return s[1 : len(s)-1]
		}
	}
	return s
}

// dirExists reports whether the given absolute path exists and is a directory.
func dirExists(absPath string) bool {
	info, err := os.Stat(absPath)
	return err == nil && info.IsDir()
}

// fileExists reports whether the given absolute path exists and is a regular file.
func fileExists(absPath string) bool {
	info, err := os.Stat(absPath)
	return err == nil && !info.IsDir()
}
