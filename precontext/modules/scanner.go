// Package modules 解析依赖清单并产出模块前置上下文。
package modules

import (
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// Spec 表示从依赖清单文件中解析出的单条依赖信息。
type Spec struct {
	Ecosystem string
	Path      string
	Version   string
	Indirect  bool
	Replace   string
	Line      int
	Alias     string
}

// ModuleNodeID 生成模块节点的规范 ToNode ID。
func ModuleNodeID(ecosystem, path, version string) string {
	return basetypes.ToNode{
		NodeKind:   basetypes.KindModule,
		Name:       basetypes.ShortModuleName(path),
		PkgName:    path,
		Language:   ecosystem,
		Version:    version,
		IsResolved: true,
	}.ToNodeID()
}

func moduleNodeID(ecosystem, path, version string) string {
	return ModuleNodeID(ecosystem, path, version)
}

func shortName(path string) string {
	if path == "" {
		return ""
	}
	parts := strings.Split(path, "/")
	last := parts[len(parts)-1]
	if isMajorVersionSegment(last) && len(parts) >= 2 {
		return parts[len(parts)-2]
	}
	return last
}

func isMajorVersionSegment(s string) bool {
	if len(s) < 2 || s[0] != 'v' {
		return false
	}
	for i := 1; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
