package manifest

import (
	"bufio"
	"bytes"
	"sort"
	"strings"
)

// ParseYarnLock parses a Yarn v1 classic lock file, converting each locked
// dependency into a Spec struct and returning them.
// The file uses Yarn's custom pseudo-YAML format: dependency blocks are
// separated by blank lines, each starting with one or more
// "<name>@<range>" keys, followed by a version "X.Y.Z" line recording the
// actual version. This parser is line-scanned and intentionally lean: it
// extracts only the final locked version per block, ignoring other fields
// (resolution URL, integrity hash, sub-dependencies — none needed for graph
// lookup).
//
// Yarn Berry (2.x+) uses standard YAML syntax with a different file
// structure; a separate branch can be added later to handle it.
func ParseYarnLock(source []byte) []Spec {
	if len(source) == 0 {
		return nil
	}
	scanner := bufio.NewScanner(bytes.NewReader(source))
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)
	var (
		specs        []Spec
		pendingNames []string
		seen         = make(map[string]struct{})
	)
	for scanner.Scan() {
		raw := scanner.Text()
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			pendingNames = nil
			continue
		}
		// Block header: a line ending in ':', containing one or more
		// "<name>@<range>" keys separated by ', '.
		if strings.HasSuffix(line, ":") && !strings.HasPrefix(raw, " ") && !strings.HasPrefix(raw, "\t") {
			pendingNames = parseYarnHeaderNames(strings.TrimSuffix(line, ":"))
			continue
		}
		// Extract the version line within the current block.
		if strings.HasPrefix(line, "version ") {
			version := strings.Trim(strings.TrimPrefix(line, "version "), `"`)
			if version == "" || len(pendingNames) == 0 {
				continue
			}
			for _, name := range pendingNames {
				key := name + "@" + version
				if _, ok := seen[key]; ok {
					continue
				}
				seen[key] = struct{}{}
				specs = append(specs, Spec{
					Ecosystem: "npm",
					Path:      name,
					Version:   version,
				})
			}
			pendingNames = nil
		}
	}
	sort.Slice(specs, func(i, j int) bool {
		if specs[i].Path != specs[j].Path {
			return specs[i].Path < specs[j].Path
		}
		return specs[i].Version < specs[j].Version
	})
	return specs
}

// parseYarnHeaderNames parses the block header of a Yarn v1 lock file and
// extracts the package names within.
// The header consists of multiple "<name>@<range>" entries separated by
// comma + space. Supports both double-quoted scoped packages and plain names.
// The trailing @<range> suffix is stripped, and duplicate names are
// deduplicated (e.g. lodash@^4.0.0, lodash@^4.17.0 yields a single lodash).
func parseYarnHeaderNames(header string) []string {
	parts := strings.Split(header, ", ")
	out := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		p = strings.Trim(p, `"`)
		if p == "" {
			continue
		}
		// Find the version separator '@', being careful to distinguish a
		// scope prefix '@': if the first char is '@', it's a scoped package,
		// so skip the leading char before searching for the separator.
		var atIdx int
		if strings.HasPrefix(p, "@") {
			// scoped: skip the leading '@', then search for the next '@'.
			atIdx = strings.Index(p[1:], "@")
			if atIdx >= 0 {
				atIdx++
			}
		} else {
			atIdx = strings.Index(p, "@")
		}
		if atIdx < 0 {
			continue
		}
		name := p[:atIdx]
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, name)
	}
	return out
}
