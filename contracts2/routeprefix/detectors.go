// Package routeprefix 提供路由前缀检测与拼接功能。
package routeprefix

import (
	"regexp"
	"strings"
)

// RouterPrefix 表示从源文件中提取的路由前缀声明。
type RouterPrefix struct {
	Prefix  string // 提取的前缀路径
	Name    string // 路由器变量名
	Line    int    // 声明所在行
	IsMount bool   // 是否是挂载点 (app.use/include_router)
}

// PrefixDetector 检测文件中的路由器前缀声明。
type PrefixDetector interface {
	Detect(filePath string, src []byte) []RouterPrefix
	SupportedLanguages() []string
}

// 预编译正则表达式
var (
	fastAPIRouterRe  = regexp.MustCompile(`(?m)^\s*(?P<name>\w+)\s*=\s*APIRouter\s*\(\s*prefix\s*=\s*["']([^"']+)["']`)
	fastAPIIncludeRe = regexp.MustCompile(`(?m)include_router\s*\(\s*(?P<name>\w+)\s*,\s*prefix\s*=\s*["']([^"']+)["']`)
	expressUseRe     = regexp.MustCompile(`(?m)app\.use\s*\(\s*["']([^"']+)["']\s*,\s*(?P<name>\w+)`)
	nestControllerRe = regexp.MustCompile(`(?m)@Controller\s*\(\s*["']([^"']+)["']`)
)

// FastAPIDetector 检测 FastAPI 框架的路由前缀声明。
type FastAPIDetector struct{}

// Detect 从 Python 源码中提取 FastAPI APIRouter 前缀。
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

// SupportedLanguages 返回 FastAPI 检测器支持的语言。
func (d FastAPIDetector) SupportedLanguages() []string { return []string{"python"} }

// ExpressDetector 检测 Express 框架的路由挂载声明。
type ExpressDetector struct{}

// Detect 从 JavaScript/TypeScript 源码中提取 app.use 挂载前缀。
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

// SupportedLanguages 返回 Express 检测器支持的语言。
func (d ExpressDetector) SupportedLanguages() []string { return []string{"javascript", "typescript"} }

// NestJSDetector 检测 NestJS 框架的 Controller 前缀声明。
type NestJSDetector struct{}

// Detect 从 TypeScript 源码中提取 @Controller 装饰器前缀。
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

// SupportedLanguages 返回 NestJS 检测器支持的语言。
func (d NestJSDetector) SupportedLanguages() []string { return []string{"typescript"} }

// DefaultDetectors 返回所有内置的前缀检测器。
func DefaultDetectors() []PrefixDetector {
	return []PrefixDetector{
		FastAPIDetector{},
		ExpressDetector{},
		NestJSDetector{},
	}
}

// countLines 根据字节偏移量计算行号 (1-based)。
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

// getMatchGroup 从正则命名组中获取匹配的文本。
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

// findClassNameAfterLine 在指定行之后查找第一个类名声明。
func findClassNameAfterLine(lines []string, fromLine int) string {
	classRe := regexp.MustCompile(`class\s+(\w+)`)
	for i := fromLine - 1; i < len(lines); i++ {
		if m := classRe.FindStringSubmatch(lines[i]); m != nil {
			return m[1]
		}
	}
	return ""
}

// detectForFile 使用所有检测器分析文件并返回合并结果。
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

// languageMatch 判断文件扩展名是否匹配支持的语言。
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
