// Package routeguard 提供路径分类功能，区分 HTTP 路由路径与文件系统/配置路径。
package routeguard

import (
	"regexp"
	"strings"
)

var (
	dotFileRe    = regexp.MustCompile(`\.[a-zA-Z]{2,5}$`)
	windowsRe    = regexp.MustCompile(`^[A-Za-z]:[\\/]`)
	schemeRe     = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*(:/{1,2}|:\\\\)`)
	absoluteRe   = regexp.MustCompile(`^(/usr|/var|/etc|/home|/opt|/tmp|/bin|/srv|/root|/mnt|/media|/lib|/proc|/sys)[\\/]`)
	relativeRe   = regexp.MustCompile(`^\.\.?[\\/]`)
	apiVersionRe = regexp.MustCompile(`^/api/v\d+\.\d+/`)
)

// knownAPIPrefixes 定义已知的 API 路径前缀白名单。
var knownAPIPrefixes = []string{
	"/api", "/v1", "/v2", "/v3",
	"/health", "/ready", "/healthz", "/readyz",
	"/metrics", "/status", "/ping",
	"/swagger", "/openapi", "/actuator", "/graphql",
}

// IsHTTPPath 判断给定字符串是否像一个 HTTP 路由路径。
// 返回 true 表示应作为 HTTP 契约处理，返回 false 表示应忽略（文件/配置/静态资源路径）。
func IsHTTPPath(path string) bool {
	return IsHTTPPathWithConfidence(path) >= 0.5
}

// IsHTTPPathWithConfidence 返回路径是 HTTP 路由的置信度 (0.0-1.0)。
// 用于需要模糊判断的场景，置信度低于阈值时调用方可选择丢弃。
func IsHTTPPathWithConfidence(path string) float64 {
	if strings.TrimSpace(path) == "" {
		return 0
	}

	if isDefinitelyNotHTTP(path) {
		return 0
	}

	if isDefinitelyHTTP(path) {
		return 1
	}
	if strings.HasPrefix(path, "/") {
		return 0.7
	}

	return fuzzyScore(path)
}

// isDefinitelyNotHTTP 快速排除非 HTTP 路径。
func isDefinitelyNotHTTP(path string) bool {
	if path == "/" {
		return false
	}

	last := len(path) - 1
	if last >= 0 && path[last] == '/' {
		return true
	}

	if last >= 0 && path[last] == '.' {
		return true
	}

	if schemeRe.MatchString(path) {
		return true
	}

	if windowsRe.MatchString(path) {
		return true
	}

	if relativeRe.MatchString(path) {
		return true
	}

	if absoluteRe.MatchString(path) {
		return true
	}

	if hasFileExtension(path) {
		return true
	}

	return false
}

// isDefinitelyHTTP 快速确认 HTTP 路径。
func isDefinitelyHTTP(path string) bool {
	if path == "/" {
		return true
	}

	if !strings.HasPrefix(path, "/") {
		return false
	}

	if hasRESTParam(path) {
		return true
	}

	if hasQueryString(path) {
		return true
	}

	if hasKnownAPIPrefix(path) {
		return true
	}

	return false
}

// hasFileExtension 检测路径最后一段是否包含文件扩展名。
func hasFileExtension(path string) bool {
	lastSlash := strings.LastIndexAny(path, "/\\")
	tail := path
	if lastSlash >= 0 {
		tail = path[lastSlash+1:]
	}
	if tail == "" || strings.HasPrefix(tail, ".") {
		return len(tail) > 1
	}
	return dotFileRe.MatchString(tail)
}

// hasRESTParam 检测是否包含 REST 路径参数标记。
func hasRESTParam(path string) bool {
	return strings.ContainsAny(path, "{<") || strings.Contains(path, ":")
}

// hasQueryString 检测是否包含查询字符串。
func hasQueryString(path string) bool {
	return strings.Contains(path, "?")
}

// hasKnownAPIPrefix 匹配已知 API 路径前缀。
func hasKnownAPIPrefix(path string) bool {
	for _, prefix := range knownAPIPrefixes {
		if path == prefix || strings.HasPrefix(path, prefix+"/") {
			return true
		}
	}
	return false
}

// fuzzyScore 对模糊路径给出置信度评分。
func fuzzyScore(path string) float64 {
	if apiVersionRe.MatchString(path) {
		return 0.7
	}

	if !strings.Contains(path, "/") && len(path) <= 30 {
		return 0.3
	}

	return 0.0
}
