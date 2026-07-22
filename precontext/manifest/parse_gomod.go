package manifest

import (
	"bufio"
	"bytes"
	"strings"
)

// ParseGoMod parses go.mod file content, converting each dependency into a
// Spec struct and returning the collection.
// Supports three common syntax forms:
// 1. Single-line: require github.com/foo/bar v1.0.0
// 2. Block group:  require ( ... )
// 3. Replace rule:  replace github.com/foo/bar => ./local/bar
//
// Automatically recognizes the // indirect marker and assigns it to the
// corresponding dependency; ignores comments and blank lines.
// Fault-tolerant: returns whatever valid content was parsed even when the
// file contains syntax errors. The indexer follows a best-effort strategy
// and does not abort the overall flow due to malformed go.mod input.
func ParseGoMod(source []byte) []Spec {
	if len(source) == 0 {
		return nil
	}
	var specs []Spec
	scanner := bufio.NewScanner(bytes.NewReader(source))
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	inRequire := false
	inReplace := false
	lineNum := 0
	replaces := map[string]string{}
	for scanner.Scan() {
		lineNum++
		raw := scanner.Text()
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "//") {
			continue
		}
		// Block markers.
		switch {
		case strings.HasPrefix(line, "require ("):
			inRequire = true
			continue
		case strings.HasPrefix(line, "replace ("):
			inReplace = true
			continue
		case line == ")":
			inRequire = false
			inReplace = false
			continue
		}
		// Collect all replace rules first, then back-fill the replacement
		// path into the matching require dependency's Spec by module path.
		// Supports both single-line and block-group syntax.
		if strings.HasPrefix(line, "replace ") || inReplace {
			from, to := parseReplace(line)
			if from != "" {
				replaces[from] = to
			}
			continue
		}
		// Require directives.
		var modulePath, version string
		var directiveLine = lineNum
		switch {
		case strings.HasPrefix(line, "require ") && !strings.Contains(line, "("):
			parts := strings.Fields(line)
			if len(parts) >= 3 {
				modulePath = parts[1]
				version = parts[2]
			}
		case inRequire:
			parts := strings.Fields(line)
			if len(parts) >= 2 && strings.Contains(parts[0], "/") {
				modulePath = parts[0]
				version = parts[1]
			}
		}
		if modulePath == "" {
			continue
		}
		spec := Spec{
			Ecosystem: "go",
			Path:      modulePath,
			Version:   version,
			Indirect:  strings.Contains(raw, "// indirect"),
			Line:      directiveLine,
		}
		specs = append(specs, spec)
	}
	// Back-fill the replacement target path for all matching dependencies.
	// Processing happens after the full file is traversed, so replace rules
	// written after require declarations are still correctly associated.
	for i := range specs {
		if to, ok := replaces[specs[i].Path]; ok {
			specs[i].Replace = to
		}
	}
	return specs
}

// parseReplace extracts the original and target module paths from a replace
// directive line. Returns empty strings if the line does not match the
// standard `from [version] => to [version]` format.
// Version info within the replace directive is ignored — it carries no
// useful graph information, as dependency versions are tracked by require
// directives.
func parseReplace(line string) (from, to string) {
	line = strings.TrimPrefix(line, "replace ")
	idx := strings.Index(line, "=>")
	if idx < 0 {
		return "", ""
	}
	left := strings.TrimSpace(line[:idx])
	right := strings.TrimSpace(line[idx+2:])
	if left == "" || right == "" {
		return "", ""
	}
	// Drop optional version on the from side (`module v1.x => target`).
	if parts := strings.Fields(left); len(parts) > 0 {
		left = parts[0]
	}
	if parts := strings.Fields(right); len(parts) > 0 {
		right = parts[0]
	}
	return left, right
}
