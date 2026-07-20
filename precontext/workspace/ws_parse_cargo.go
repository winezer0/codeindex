package workspace

import "github.com/pelletier/go-toml/v2"

// ParseCargoWorkspace 解析 Cargo.toml 文件，提取 [workspace] 节点下的成员规则与排除规则
// Cargo 配置文件可以是纯工作区根目录、普通项目包，也可二者兼具。本方法仅解析 [workspace] 相关配置。
// 若文件中不存在 [workspace] 节点，则返回两组空切片，表示当前并非工作区根目录
func ParseCargoWorkspace(source []byte) (members, exclude []string) {
	if len(source) == 0 {
		return nil, nil
	}
	var manifest struct {
		Workspace *struct {
			Members []string `toml:"members"`
			Exclude []string `toml:"exclude"`
		} `toml:"workspace"`
	}
	if err := toml.Unmarshal(source, &manifest); err != nil {
		return nil, nil
	}
	if manifest.Workspace == nil {
		return nil, nil
	}
	return cleanPatterns(manifest.Workspace.Members), cleanPatterns(manifest.Workspace.Exclude)
}
