package manifest

import (
	"regexp"
	"sort"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// ParsePyProject 解析 Python 项目的 pyproject.toml 配置文件，提取所有依赖项并转为 Spec 结构体列表
// 同时兼容两种主流写法：
// 1. PEP 621 标准格式：[project] 节点下 dependencies 数组声明依赖
// 2. Poetry 格式：[tool.poetry.dependencies] 节点声明依赖
// 可选依赖分组 [project.optional-dependencies] 会将分组名称存入 Replace 字段，
// 复用该字段的设计与 NPM 开发依赖保持一致，便于后续按分组筛选依赖。
//
// 版本约束原样保留：不标准化 PEP 440 版本语法、Poetry ^/~ 版本范围；
// 最终实际锁定版本由锁文件（poetry.lock、uv.lock、requirements.txt）维护，
// 后续可新增解析器读取锁文件替换为真实版本。
func ParsePyProject(source []byte) []Spec {
	if len(source) == 0 {
		return nil
	}
	var manifest struct {
		Project struct {
			Dependencies         []string            `toml:"dependencies"`
			OptionalDependencies map[string][]string `toml:"optional-dependencies"`
		} `toml:"project"`
		Tool struct {
			Poetry struct {
				Dependencies    map[string]any `toml:"dependencies"`
				DevDependencies map[string]any `toml:"dev-dependencies"`
			} `toml:"poetry"`
		} `toml:"tool"`
	}
	if err := toml.Unmarshal(source, &manifest); err != nil {
		return nil
	}

	var specs []Spec
	// PEP 621 dependencies: list of `name<spec>` strings.
	for _, dep := range manifest.Project.Dependencies {
		name, version := splitPEP508(dep)
		if name == "" {
			continue
		}
		specs = append(specs, Spec{
			Ecosystem: "pypi",
			Path:      name,
			Version:   version,
		})
	}
	// PEP 621 optional groups: each group name lands on Replace so
	// agents can scope by group later. Sorted within each group for
	// determinism.
	groupNames := make([]string, 0, len(manifest.Project.OptionalDependencies))
	for g := range manifest.Project.OptionalDependencies {
		groupNames = append(groupNames, g)
	}
	sort.Strings(groupNames)
	for _, group := range groupNames {
		entries := manifest.Project.OptionalDependencies[group]
		groupSpecs := make([]Spec, 0, len(entries))
		for _, dep := range entries {
			name, version := splitPEP508(dep)
			if name == "" {
				continue
			}
			groupSpecs = append(groupSpecs, Spec{
				Ecosystem: "pypi",
				Path:      name,
				Version:   version,
				Indirect:  true,
				Replace:   group,
			})
		}
		sort.Slice(groupSpecs, func(i, j int) bool {
			return groupSpecs[i].Path < groupSpecs[j].Path
		})
		specs = append(specs, groupSpecs...)
	}
	// Poetry shape: name → spec (string or table). When a table is
	// given we take its `version` field, when a bare string we keep
	// it verbatim.
	specs = append(specs, poetryBlock(manifest.Tool.Poetry.Dependencies, "")...)
	specs = append(specs, poetryBlock(manifest.Tool.Poetry.DevDependencies, "dev")...)
	return specs
}

// poetryBlock 解析 Poetry 配置中 [tool.poetry.*-dependencies] 节点，转换为 Spec 依赖列表
// Poetry 是 Python 生态中主流的项目依赖管理 & 打包工具，对标 pip + setuptools + virtualenv
// 依赖值支持两种形式：纯版本字符串、包含 version 字段的内嵌表。
// 例如带扩展依赖的写法：requests = { version = "^2.0", extras = ["socks"] }，
// 会从内嵌表中提取版本信息。
// kind：用于标记依赖类型，区分生产依赖与开发依赖
func poetryBlock(deps map[string]any, kind string) []Spec {
	if len(deps) == 0 {
		return nil
	}
	out := make([]Spec, 0, len(deps))
	for name, raw := range deps {
		if name == "python" {
			// `python = "^3.10"` is a Python interpreter
			// constraint, not a dependency. Skip.
			continue
		}
		var version string
		switch v := raw.(type) {
		case string:
			version = v
		case map[string]any:
			if s, ok := v["version"].(string); ok {
				version = s
			}
		}
		out = append(out, Spec{
			Ecosystem: "pypi",
			Path:      name,
			Version:   version,
			Indirect:  kind != "",
			Replace:   kind,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Path < out[j].Path
	})
	return out
}

// pep508Re 用于解析 PEP 508 格式依赖字符串，分离出包名与版本约束
// 示例：
// requests>=2.0   → 包名：requests，版本约束：>=2.0
// flask[async]==2.0.0 → 包名：flask，版本约束：==2.0.0
// numpy            → 包名：numpy，版本约束：空
// 解析时会舍弃环境标记（如 pkg; python_version<'3.9'）和远程链接安装形式（pkg @ https://...），
// 这类内容仅代表安装环境与来源，不属于依赖图谱所需的核心标识信息。
var pep508Re = regexp.MustCompile(`^([A-Za-z0-9_.\-]+)`)

// splitPEP508 解析 PEP 508 规范的 Python 依赖字符串，拆分出包名与版本约束
// 处理逻辑：
// 1. 遇到分号 ; 截断，丢弃环境条件标记
// 2. 遇到空格+@ 截断，丢弃远程链接安装地址
// 3. 移除方括号 [] 内的扩展组件标识
// 最后通过正则提取纯包名，剩余部分作为版本约束字符串返回
func splitPEP508(dep string) (name, version string) {
	dep = strings.TrimSpace(dep)
	// Drop environment markers and URL specs at the first ';' / ' @ '.
	if idx := strings.Index(dep, ";"); idx >= 0 {
		dep = strings.TrimSpace(dep[:idx])
	}
	if idx := strings.Index(dep, " @ "); idx >= 0 {
		dep = strings.TrimSpace(dep[:idx])
	}
	// Drop extras (the `[group]` suffix).
	if idx := strings.Index(dep, "["); idx >= 0 {
		end := strings.Index(dep, "]")
		if end < 0 {
			return "", ""
		}
		dep = strings.TrimSpace(dep[:idx]) + strings.TrimSpace(dep[end+1:])
	}
	m := pep508Re.FindString(dep)
	if m == "" {
		return "", ""
	}
	name = m
	version = strings.TrimSpace(dep[len(m):])
	return name, version
}
