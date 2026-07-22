package manifest

import (
	"bufio"
	"bytes"
	"sort"
	"strings"
)

// ParsePnpmLock parses the pnpm-lock.yaml lock file (pnpm v6+).
// The file uses standard YAML format; under the top-level packages node,
// keys follow the pattern "/<name>@<version>". Each dependency is converted
// into a Spec struct holding the canonical package name and version.
//
// Example pnpm-lock.yaml structure:
//
//	packages:
//	  /react@18.2.0:
//	    resolution: {...}
//	  /lodash@4.17.21:
//	    ...
//
// This parser extracts only the key information, ignoring redundant
// metadata such as hashes and indirect-dep flags — none of which contribute
// to dependency graph construction. Line-scanning is used to avoid the
// performance and behavioral quirks of YAML libraries on deeply nested
// structures.
func ParsePnpmLock(source []byte) []Spec {
	if len(source) == 0 {
		return nil
	}
	scanner := bufio.NewScanner(bytes.NewReader(source))
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)
	var (
		specs      []Spec
		inPackages bool
		seen       = make(map[string]struct{})
	)
	for scanner.Scan() {
		raw := scanner.Text()
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		// Top-level non-indented line: used to detect entering/leaving the
		// packages block. When a non-indented line with a different field
		// appears, the dependency block has ended.
		if !strings.HasPrefix(raw, " ") && !strings.HasPrefix(raw, "\t") {
			inPackages = trimmed == "packages:"
			continue
		}
		if !inPackages {
			continue
		}

		// Dependency entry headers are exactly two spaces + '/' prefix;
		// non-header lines are filtered out. Each package block header looks
		// like `/<name>@<version>:` with exactly two-space indentation. Child
		// keys are indented further.
		if !strings.HasPrefix(raw, "  /") {
			continue
		}
		key := strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(raw), "/"), ":")
		key = strings.TrimSuffix(key, "(") // strip peer-suffix start when present

		// The version is the last `@` segment, accounting for
		// scoped packages (which start with `@scope/`).
		var atIdx int
		if strings.HasPrefix(key, "@") {
			atIdx = strings.LastIndex(key, "@")
		} else {
			atIdx = strings.Index(key, "@")
		}
		if atIdx <= 0 {
			continue
		}
		name := key[:atIdx]
		version := key[atIdx+1:]
		// Trim peer-dep suffix (`@types/node@20.11.5_typescript@5.3.3`).
		if i := strings.Index(version, "_"); i >= 0 {
			version = version[:i]
		}
		if name == "" || version == "" {
			continue
		}
		dedupKey := name + "@" + version
		if _, ok := seen[dedupKey]; ok {
			continue
		}
		seen[dedupKey] = struct{}{}
		specs = append(specs, Spec{
			Ecosystem: "npm",
			Path:      name,
			Version:   version,
		})
	}
	sort.Slice(specs, func(i, j int) bool {
		if specs[i].Path != specs[j].Path {
			return specs[i].Path < specs[j].Path
		}
		return specs[i].Version < specs[j].Version
	})
	return specs
}
