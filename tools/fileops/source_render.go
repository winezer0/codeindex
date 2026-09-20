package fileops

import (
	"fmt"
	"strconv"
	"strings"
)

// RenderSource renders source with optional original-file line numbers.
func RenderSource(content string, startLine int, includeLineNumbers bool) string {
	if !includeLineNumbers {
		return content
	}
	if startLine <= 0 {
		startLine = 1
	}
	lines := strings.Split(content, "\n")
	width := len(strconv.Itoa(startLine + len(lines) - 1))
	var rendered strings.Builder
	for index, line := range lines {
		line = strings.TrimSuffix(line, "\r")
		fmt.Fprintf(&rendered, "%*d | %s", width, startLine+index, line)
		if index < len(lines)-1 {
			rendered.WriteByte('\n')
		}
	}
	return rendered.String()
}

func includeLineNumbers(value *bool) bool {
	return value != nil && *value
}
