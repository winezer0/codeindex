package manifest

import (
	"regexp"
	"sort"
	"strings"
)

var gradleDependencyPattern = regexp.MustCompile(`(?m)^\s*([A-Za-z][A-Za-z0-9_]*)\s*\(?\s*["']([^"']+)["']`)

// ParseGradleDependencies parses common Groovy and Kotlin Gradle coordinates.
func ParseGradleDependencies(source []byte) []Spec {
	if len(source) == 0 {
		return nil
	}
	result := make([]Spec, 0)
	for _, match := range gradleDependencyPattern.FindAllStringSubmatch(string(source), -1) {
		if len(match) != 3 || !isGradleDependencyConfiguration(match[1]) {
			continue
		}
		parts := strings.Split(match[2], ":")
		if len(parts) < 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
			continue
		}
		kind := match[1]
		indirect := strings.HasPrefix(kind, "test") || kind == "compileOnly" || kind == "runtimeOnly" || kind == "kapt"
		result = append(result, Spec{Ecosystem: "gradle", Path: parts[0] + ":" + parts[1], Version: strings.Join(parts[2:], ":"), Indirect: indirect, Replace: kindIf(indirect, kind)})
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Path != result[j].Path {
			return result[i].Path < result[j].Path
		}
		return result[i].Version < result[j].Version
	})
	return result
}

func isGradleDependencyConfiguration(value string) bool {
	switch value {
	case "implementation", "api", "compile", "compileOnly", "runtimeOnly", "runtime", "kapt", "testImplementation", "testCompile", "testRuntimeOnly":
		return true
	default:
		return false
	}
}

func kindIf(condition bool, value string) string {
	if condition {
		return value
	}
	return ""
}
