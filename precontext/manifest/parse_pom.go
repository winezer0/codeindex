package manifest

import (
	"encoding/xml"
	"sort"
	"strings"
)

// ParsePomXML 解析 Maven 项目的 pom.xml 配置文件，将每一个 <dependency> 依赖节点转换为 Spec 结构体。
// Maven 采用坐标格式标识依赖：以 组织ID:项目ID（groupId:artifactId）作为依赖名称，
// 版本号由独立子节点单独定义。
// 作用域属性（scope）包含 compile、test、provided、runtime、system、import 等类型，
// 沿用 NPM 等组件库的统一字段映射规则：
// compile 为默认生产依赖，不额外标记 Replace 字段；
// 其余所有作用域均将 Replace 设为对应作用域名称，并将 Indirect 置为 true，
// 便于后续筛选仅生产环境使用的依赖。
//
// 版本字符串中包含的 Maven 变量引用（如 ${project.version}、${spring.version}）会原样保留。
// 后续可扩展功能，实现解析 <properties> 节点及继承父级配置来替换变量；
// 当前版本保持逻辑精简，因为 Maven 最终确定的实际版本以锁文件或
// mvn dependency:tree 命令输出为准，而非 pom.xml 原始配置。
func ParsePomXML(source []byte) []Spec {
	if len(source) == 0 {
		return nil
	}
	var manifest struct {
		Dependencies struct {
			Dependency []struct {
				GroupID    string `xml:"groupId"`
				ArtifactID string `xml:"artifactId"`
				Version    string `xml:"version"`
				Scope      string `xml:"scope"`
			} `xml:"dependency"`
		} `xml:"dependencies"`
	}
	if err := xml.Unmarshal(source, &manifest); err != nil {
		return nil
	}
	specs := make([]Spec, 0, len(manifest.Dependencies.Dependency))
	for _, d := range manifest.Dependencies.Dependency {
		if d.GroupID == "" || d.ArtifactID == "" {
			continue
		}
		scope := strings.TrimSpace(d.Scope)
		isProduction := scope == "" || scope == "compile"
		spec := Spec{
			Ecosystem: "maven",
			Path:      d.GroupID + ":" + d.ArtifactID,
			Version:   strings.TrimSpace(d.Version),
		}
		if !isProduction {
			spec.Indirect = true
			spec.Replace = scope
		}
		specs = append(specs, spec)
	}
	// 统一输出顺序：XML 解析会保留文件原始排版顺序，
	// 后续去重与生成关联边环节则改为按字母顺序排序，
	// 保证多次运行结果可对比、差异查看更友好。
	sort.Slice(specs, func(i, j int) bool {
		return specs[i].Path < specs[j].Path
	})
	return specs
}
