// Package entrypoints identifies framework entry points in source files.
//
// Entry points are symbols/files that are only ever invoked by the framework
// runtime, never directly by business code (e.g. Alembic migrations, Next.js
// pages, ASP.NET hosts, Spring controllers). Without marking them, dead-code
// analysis would falsely flag this code as unreachable.
package entrypoints

import (
	"path"
	"strings"
	"sync"

	"github.com/winezer0/parser/basetypes"
)

// Input represents the data needed for single-file entry point detection.
// Parameter RelPath is the repository-relative path, Lang is the language name, Src is optional source code content;
// The return value is written by the specific Detector into the node Meta and entry edges in Result.
type Input struct {
	RelPath string
	Lang    string
	Src     []byte
	Result  *basetypes.ExtractionResult
}

// Detector defines a registrable framework entry point detector.
// Supports checks if the language is supported, Detect returns the number of newly marked entry points.
type Detector interface {
	Supports(lang string) bool
	Detect(input Input) int
}

// Meta tags written to node Meta maps.
const (
	MetaEntryKinds = "entry_points"
)

var (
	registryMu sync.RWMutex
	registry   = defaultDetectors()
)

// Register registers an entry point detector.
// Parameter d is the detector implementation; nil detectors are ignored.
func Register(d Detector) {
	if d == nil {
		return
	}
	registryMu.Lock()
	defer registryMu.Unlock()
	registry = append(registry, d)
}

// Detect runs single-file entry point detection using optional source code.
// Parameter relPath is the repository-relative path, lang is the language name, src is the file source code, result is the extraction result to be supplemented;
// The return value is the number of newly marked entry points.
func Detect(relPath, lang string, src []byte, result *basetypes.ExtractionResult) int {
	if result == nil {
		return 0
	}
	input := Input{
		RelPath: normalizePath(relPath),
		Lang:    strings.ToLower(strings.TrimSpace(lang)),
		Src:     src,
		Result:  result,
	}

	total := 0
	for _, detector := range registeredDetectors() {
		if detector.Supports(input.Lang) {
			total += detector.Detect(input)
		}
	}
	return total
}

// IsEntryPoint determines whether a node has been marked as a framework entry point.
// Parameter n is the node to check; the return value indicates whether entry_points is non-empty.
func IsEntryPoint(n *basetypes.Node) bool {
	return EntryPointKind(n) != ""
}

// EntryPointKind returns the primary entry point type of a node.
// Parameter n is the node to check; returns the first element of entry_points, empty value means it is not an entry point.
func EntryPointKind(n *basetypes.Node) string {
	kinds := EntryPointKinds(n)
	if len(kinds) == 0 {
		return ""
	}
	return kinds[0]
}

// EntryPointKinds returns all entry point types of a node.
// Parameter n is the node to check; the return value is ordered by write sequence.
func EntryPointKinds(n *basetypes.Node) []string {
	if n == nil || n.Meta == nil {
		return nil
	}
	return metaKinds(n.Meta[MetaEntryKinds])
}

func defaultDetectors() []Detector {
	return []Detector{
		alembicDetector{},
		nextJSDetector{},
		aspNetDetector{},
		javaDetector{},
	}
}

func registeredDetectors() []Detector {
	registryMu.RLock()
	defer registryMu.RUnlock()
	out := make([]Detector, len(registry))
	copy(out, registry)
	return out
}

func normalizePath(relPath string) string {
	return path.Clean(strings.ReplaceAll(relPath, "\\", "/"))
}
