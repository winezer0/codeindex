// Package manifest 解析依赖清单并产出模块前置上下文。
package manifest

import (
	"os"
	"path/filepath"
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

// ScanRoot 扫描仓库根目录中的已知依赖清单并返回依赖描述。
func ScanRoot(absRoot string) []Spec {
	var allSpecs []Spec
	if data, err := os.ReadFile(filepath.Join(absRoot, "go.mod")); err == nil {
		allSpecs = append(allSpecs, ParseGoMod(data)...)
	}
	if data, err := os.ReadFile(filepath.Join(absRoot, "package.json")); err == nil {
		allSpecs = append(allSpecs, ParsePackageJSON(data)...)
	}
	if data, err := os.ReadFile(filepath.Join(absRoot, "requirements.txt")); err == nil {
		allSpecs = append(allSpecs, ParseRequirementsTxt(data)...)
	} else if data, err := os.ReadFile(filepath.Join(absRoot, "pyproject.toml")); err == nil {
		allSpecs = append(allSpecs, ParsePyProject(data)...)
	}
	if data, err := os.ReadFile(filepath.Join(absRoot, "Cargo.toml")); err == nil {
		allSpecs = append(allSpecs, ParseCargoToml(data)...)
	}
	if data, err := os.ReadFile(filepath.Join(absRoot, "pom.xml")); err == nil {
		allSpecs = append(allSpecs, ParsePomXML(data)...)
	}
	return allSpecs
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
