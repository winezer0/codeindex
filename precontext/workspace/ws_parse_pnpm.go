package workspace

import "strings"

// ParsePnpmWorkspaceYAML parses a pnpm-workspace.yaml file and reads the
// workspace member rules from the top-level packages list.
// This method uses line-by-line scanning instead of a YAML library: the file
// structure is simple and flat, which avoids a third-party dependency and
// sidesteps parsing differences between YAML libraries for block and flow
// sequences. Returns nil if no packages key is present.
func ParsePnpmWorkspaceYAML(source []byte) []string {
	if len(source) == 0 {
		return nil
	}
	var (
		patterns   []string
		inPackages bool
	)
	for _, raw := range strings.Split(string(source), "\n") {
		line := strings.TrimRight(raw, "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		// A non-indented line is a top-level key. Matching "packages" enters its
		// section; any other key exits it.
		if !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") {
			// The key is the text before the first ':'. Taking the
			// substring (rather than trimming a trailing ':') keeps
			// `packages: [...]` — an inline flow sequence on the same
			// line — recognised as the `packages` key.
			key := trimmed
			if i := strings.IndexByte(trimmed, ':'); i >= 0 {
				key = trimmed[:i]
			}
			key = strings.TrimSpace(key)
			// `packages:` may inline a flow sequence on the same line
			// (`packages: ["a/*", "b/*"]`) — handle that before
			// switching into block-sequence mode.
			if key == "packages" {
				if idx := strings.Index(trimmed, "["); idx >= 0 {
					patterns = append(patterns, parseYAMLFlowSequence(trimmed[idx:])...)
					inPackages = false
					continue
				}
				inPackages = true
				continue
			}
			inPackages = false
			continue
		}
		if !inPackages {
			continue
		}
		// Inside `packages:` — block-sequence entries look like
		// `  - 'packages/*'`.
		if !strings.HasPrefix(trimmed, "-") {
			continue
		}
		item := strings.TrimSpace(strings.TrimPrefix(trimmed, "-"))
		item = unquoteYAMLScalar(item)
		if item != "" {
			patterns = append(patterns, item)
		}
	}
	return cleanPatterns(patterns)
}
