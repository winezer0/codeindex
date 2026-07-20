package workspace

import "encoding/json"

// ParsePackageJSONWorkspaces 解析 npm/yarn 根目录 package.json，提取工作区成员匹配规则
// 兼容两种写法：数组形式 "workspaces": ["packages/*"]
// 以及 Yarn 支持的对象形式 "workspaces": { "packages": ["packages/*"] }
// 配置文件未声明工作区则返回 nil，表示当前目录并非工作区根目录
func ParsePackageJSONWorkspaces(source []byte) []string {
	if len(source) == 0 {
		return nil
	}
	// workspaces 字段存在两种数据结构：字符串数组 / 包含 packages 数组的对象
	// 先使用原始消息解析，再区分不同格式分别处理，忽略不相关的 nohoist 配置
	var manifest struct {
		Workspaces json.RawMessage `json:"workspaces"`
	}
	if err := json.Unmarshal(source, &manifest); err != nil {
		return nil
	}
	if len(manifest.Workspaces) == 0 {
		return nil
	}
	// Array form.
	var asArray []string
	if err := json.Unmarshal(manifest.Workspaces, &asArray); err == nil {
		return cleanPatterns(asArray)
	}
	// Object form.
	var asObject struct {
		Packages []string `json:"packages"`
	}
	if err := json.Unmarshal(manifest.Workspaces, &asObject); err == nil {
		return cleanPatterns(asObject.Packages)
	}
	return nil
}
