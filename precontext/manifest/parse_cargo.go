package manifest

import (
	"sort"

	"github.com/pelletier/go-toml/v2"
)

// ParseCargoToml 解析 Rust 项目的 Cargo.toml 配置文件中的依赖节点，
// 将每一个声明的库包转换为 Spec 结构体。
// 程序会识别三类依赖区块：[dependencies] 正式生产依赖、
// [dev-dependencies] 与 [dev_dependencies] 仅用于测试的开发依赖、
// [build-dependencies] 构建脚本依赖。
// 后两类依赖会按照 NPM、Python 项目的统一约定，
// 分别将 Replace 字段标记为 dev / build，并将 Indirect 设为 true。
//
// 依赖项的值支持两种形式：纯版本字符串（如 1.0、^1.0、~1.0、=1.0），
// 或是包含配置项的内嵌表，例如 serde = { version = "1.0", features = [...] }。
// 对于基于 Git、本地路径、专属仓库且未指定版本字段的依赖，本函数会直接跳过；
// 这类依赖取自项目内部工作空间，并非来自 crates.io 带版本号的官方发布包，
// 不在本依赖图谱的统计范围内。
func ParseCargoToml(source []byte) []Spec {
	if len(source) == 0 {
		return nil
	}
	var manifest struct {
		Dependencies      map[string]any `toml:"dependencies"`
		DevDependencies   map[string]any `toml:"dev-dependencies"`
		DevDependenciesU  map[string]any `toml:"dev_dependencies"`
		BuildDependencies map[string]any `toml:"build-dependencies"`
	}
	if err := toml.Unmarshal(source, &manifest); err != nil {
		return nil
	}
	var specs []Spec
	specs = append(specs, cargoBlock(manifest.Dependencies, "")...)
	// Cargo 标准节点名为 dev-dependencies，部分旧版配置会使用下划线写法，
	// 两种形式统一识别，并均标记为 Replace="dev"
	specs = append(specs, cargoBlock(manifest.DevDependencies, "dev")...)
	specs = append(specs, cargoBlock(manifest.DevDependenciesU, "dev")...)
	specs = append(specs, cargoBlock(manifest.BuildDependencies, "build")...)
	return specs
}

// cargoBlock 解析 Cargo.toml 单个依赖区块，统一转换为 Spec 依赖列表
// deps：包名与原始依赖配置的映射集合
// kind：依赖类型标识，空字符串代表生产依赖，dev/build 分别对应开发依赖、构建依赖
// 依赖支持两种格式：纯版本字符串、包含 version 字段的内嵌配置表
// 未指定版本的 Git 依赖、本地路径依赖直接跳过，仅保留带版本的正式库包
// 最终结果按包名字典序排序，保证输出顺序稳定
func cargoBlock(deps map[string]any, kind string) []Spec {
	if len(deps) == 0 {
		return nil
	}
	out := make([]Spec, 0, len(deps))
	for name, raw := range deps {
		var version string
		switch v := raw.(type) {
		case string:
			version = v
		case map[string]any:
			if s, ok := v["version"].(string); ok {
				version = s
			}
			// 未指定版本的 Git 依赖、本地路径依赖均属于仓库内部依赖，直接跳过不处理
			if version == "" {
				continue
			}
		default:
			continue
		}
		out = append(out, Spec{
			Ecosystem: "cargo",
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
