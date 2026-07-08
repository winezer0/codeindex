package contracts

import "strings"

// ExtractShape 根据文件后缀匹配对应语言专用结构提取器，解析类型定义并返回Shape结构；
// 文件语言不支持、未解析到任何字段时返回nil；调用方需将返回结构体挂载至类型节点元数据Meta
func ExtractShape(filePath string, src []byte, startLine, endLine int) *Shape {
	lang := detectLanguage(filePath)
	switch lang {
	case "go":
		return extractGoShape(src, startLine, endLine)
	case "typescript", "javascript":
		return extractTSShape(src, startLine, endLine)
	case "python":
		return extractPythonShape(src, startLine, endLine)
	case "java", "kotlin":
		return extractJavaShape(src, startLine, endLine)
	case "dart":
		return extractDartShape(src, startLine, endLine)
	case "rust":
		return extractRustShape(src, startLine, endLine)
	case "csharp":
		return extractCSharpShape(src, startLine, endLine)
	}
	if strings.HasSuffix(filePath, ".proto") {
		return extractProtoShape(src, startLine, endLine)
	}
	return nil
}

// sliceBody 根据起止行截取源码文本，行号从1开始、左右闭区间；
// 若结束行小于等于0或小于起始行，代表语法树未记录完整范围，调用方需使用大括号匹配兜底逻辑或直接跳过
func sliceBody(src []byte, startLine, endLine int) string {
	if startLine <= 0 {
		return ""
	}
	lines := strings.Split(string(src), "\n")
	if startLine > len(lines) {
		return ""
	}
	end := endLine
	if end <= 0 || end > len(lines) {
		end = len(lines)
	}
	if end < startLine {
		end = startLine
	}
	return strings.Join(lines[startLine-1:end], "\n")
}

// braceBody 语法树缺失结束行时的兜底截取函数：从起始行向后遍历，统计大括号层级，匹配到首个闭合完整结构体范围即停止
// maxLines 限制最大读取行数，避免无限遍历超长文件
func braceBody(src []byte, startLine int, maxLines int) string {
	lines := strings.Split(string(src), "\n")
	if startLine <= 0 || startLine > len(lines) {
		return ""
	}
	depth := 0
	opened := false
	end := startLine
	limit := startLine + maxLines
	if limit > len(lines) {
		limit = len(lines)
	}
	for i := startLine - 1; i < limit; i++ {
		line := lines[i]
		for _, ch := range line {
			if ch == '{' {
				depth++
				opened = true
			} else if ch == '}' && opened {
				depth--
			}
		}
		end = i + 1
		if opened && depth <= 0 {
			break
		}
	}
	return strings.Join(lines[startLine-1:end], "\n")
}

// truncateComment 截断超长字段注释，限制文本长度防止大量注解导致Shape数据体积膨胀
func truncateComment(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 120 {
		s = s[:117] + "..."
	}
	return s
}
