// Package routeprefix provides route prefix detection and joining.
package prefix

import (
	"regexp"
	"strings"
)

// RouterPrefix represents a route prefix declaration extracted from a source file.
type RouterPrefix struct {
	Prefix  string // Extracted prefix path
	Name    string // Router variable name
	Line    int    // Declaration line number
	IsMount bool   // Whether it is a mount point (app.use/include_router)
}

// PrefixDetector detects router prefix declarations in files.
type PrefixDetector interface {
	Detect(filePath string, src []byte) []RouterPrefix
	SupportedLanguages() []string
}

// Precompiled regular expressions
var (
	fastAPIRouterRe  = regexp.MustCompile(`(?m)^\s*(?P<name>\w+)\s*=\s*APIRouter\s*\(\s*prefix\s*=\s*["']([^"']+)["']`)
	fastAPIIncludeRe = regexp.MustCompile(`(?m)include_router\s*\(\s*(?P<name>\w+)\s*,\s*prefix\s*=\s*["']([^"']+)["']`)
	expressUseRe     = regexp.MustCompile(`(?m)app\.use\s*\(\s*["']([^"']+)["']\s*,\s*(?P<name>\w+)`)
	nestControllerRe = regexp.MustCompile(`(?m)@Controller\s*\(\s*["']([^"']+)["']`)
)

// FastAPIDetector detects route prefix declarations in the FastAPI framework.
type FastAPIDetector struct{}

// Detect extracts FastAPI APIRouter prefixes from Python source code.
func (d FastAPIDetector) Detect(filePath string, src []byte) []RouterPrefix {
	var results []RouterPrefix
	lines := strings.Split(string(src), "\n")

	for _, match := range fastAPIRouterRe.FindAllStringSubmatchIndex(string(src), -1) {
		name := getMatchGroup(src, match, fastAPIRouterRe, "name")
		prefix := normalizePrefix(string(src[match[4]:match[5]]))
		line := countLines(lines, match[0])
		results = append(results, RouterPrefix{
			Prefix:  prefix,
			Name:    name,
			Line:    line,
			IsMount: false,
		})
	}

	for _, match := range fastAPIIncludeRe.FindAllStringSubmatchIndex(string(src), -1) {
		name := getMatchGroup(src, match, fastAPIIncludeRe, "name")
		prefix := normalizePrefix(string(src[match[4]:match[5]]))
		line := countLines(lines, match[0])
		results = append(results, RouterPrefix{
			Prefix:  prefix,
			Name:    name,
			Line:    line,
			IsMount: true,
		})
	}

	return results
}

// SupportedLanguages returns the languages supported by the FastAPI detector.
func (d FastAPIDetector) SupportedLanguages() []string { return []string{"python"} }

// ExpressDetector detects route mount declarations in the Express framework.
type ExpressDetector struct{}

// Detect extracts app.use mount prefixes from JavaScript/TypeScript source code.
func (d ExpressDetector) Detect(filePath string, src []byte) []RouterPrefix {
	var results []RouterPrefix
	lines := strings.Split(string(src), "\n")

	for _, match := range expressUseRe.FindAllStringSubmatchIndex(string(src), -1) {
		prefix := normalizePrefix(string(src[match[2]:match[3]]))
		name := getMatchGroup(src, match, expressUseRe, "name")
		line := countLines(lines, match[0])
		results = append(results, RouterPrefix{
			Prefix:  prefix,
			Name:    name,
			Line:    line,
			IsMount: true,
		})
	}

	return results
}

// SupportedLanguages returns the languages supported by the Express detector.
func (d ExpressDetector) SupportedLanguages() []string { return []string{"javascript", "typescript"} }

// NestJSDetector detects Controller prefix declarations in the NestJS framework.
type NestJSDetector struct{}

// Detect extracts @Controller decorator prefixes from TypeScript source code.
func (d NestJSDetector) Detect(filePath string, src []byte) []RouterPrefix {
	var results []RouterPrefix
	lines := strings.Split(string(src), "\n")

	for _, match := range nestControllerRe.FindAllStringSubmatchIndex(string(src), -1) {
		prefix := normalizePrefix(string(src[match[2]:match[3]]))
		line := countLines(lines, match[0])
		className := findClassNameAfterLine(lines, line)
		results = append(results, RouterPrefix{
			Prefix:  prefix,
			Name:    className,
			Line:    line,
			IsMount: false,
		})
	}

	return results
}

// SupportedLanguages returns the languages supported by the NestJS detector.
func (d NestJSDetector) SupportedLanguages() []string { return []string{"typescript"} }

// DefaultDetectors returns all built-in prefix detectors.
func DefaultDetectors() []PrefixDetector {
	return []PrefixDetector{
		FastAPIDetector{},
		ExpressDetector{},
		NestJSDetector{},
	}
}

// countLines calculates the line number (1-based) from a byte offset.
func countLines(lines []string, offset int) int {
	current := 0
	for i, line := range lines {
		current += len(line) + 1
		if current > offset {
			return i + 1
		}
	}
	return 1
}

// getMatchGroup retrieves matched text from a named regex group.
func getMatchGroup(src []byte, match []int, re *regexp.Regexp, name string) string {
	idx := re.SubexpIndex(name)
	if idx < 0 || idx*2+1 >= len(match) {
		return ""
	}
	start := match[idx*2]
	end := match[idx*2+1]
	if start < 0 || end < 0 {
		return ""
	}
	return string(src[start:end])
}

// findClassNameAfterLine finds the first class name declaration after the specified line.
func findClassNameAfterLine(lines []string, fromLine int) string {
	classRe := regexp.MustCompile(`class\s+(\w+)`)
	for i := fromLine - 1; i < len(lines); i++ {
		if m := classRe.FindStringSubmatch(lines[i]); m != nil {
			return m[1]
		}
	}
	return ""
}

// detectForFile analyzes a file using all detectors and returns merged results.
func detectForFile(detectors []PrefixDetector, filePath string, src []byte) []RouterPrefix {
	var prefixes []RouterPrefix
	ext := strings.ToLower(filePath)
	for _, d := range detectors {
		if languageMatch(d.SupportedLanguages(), ext) {
			prefixes = append(prefixes, d.Detect(filePath, src)...)
		}
	}
	return prefixes
}

// languageMatch checks whether the file extension matches a supported language.
func languageMatch(langs []string, ext string) bool {
	for _, lang := range langs {
		switch lang {
		case "python":
			if strings.HasSuffix(ext, ".py") {
				return true
			}
		case "javascript":
			if strings.HasSuffix(ext, ".js") {
				return true
			}
		case "typescript":
			if strings.HasSuffix(ext, ".ts") {
				return true
			}
		}
	}
	return false
}
