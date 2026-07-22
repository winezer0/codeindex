package manifest

import (
	"bufio"
	"bytes"
	"strings"
)

// ParseRequirementsTxt parses a Pip requirements.txt manifest file,
// filtering out comment and blank lines and converting each valid
// dependency into a Spec struct. Every line is parsed per the PEP 508
// dependency specification. Lines containing install-mode directives such
// as -r other.txt (include external file) or -e . (editable install) are
// ignored — they describe installation behavior, not actual dependencies.
//
// A future extension could recursively resolve -r-included external files;
// for now only the current single file is parsed, which covers the vast
// majority of real-world use cases.
func ParseRequirementsTxt(source []byte) []Spec {
	if len(source) == 0 {
		return nil
	}
	var specs []Spec
	scanner := bufio.NewScanner(bytes.NewReader(source))
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		// Drop trailing inline comment.
		if i := strings.Index(line, "#"); i > 0 {
			line = strings.TrimSpace(line[:i])
		}
		if strings.HasPrefix(line, "-") {
			// `-r`, `-e`, `--index-url`, etc. — skip.
			continue
		}
		name, version := splitPEP508(line)
		if name == "" {
			continue
		}
		specs = append(specs, Spec{
			Ecosystem: "pypi",
			Path:      name,
			Version:   version,
		})
	}
	return specs
}
