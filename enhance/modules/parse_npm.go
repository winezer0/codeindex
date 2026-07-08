package modules

import (
	"encoding/json"
	"sort"
	"strings"
)

// ParsePackageJSON 解析 npm 体系下的 package.json 文件
// 依次读取 dependencies、devDependencies、peerDependencies、optionalDependencies 等依赖区块，
// 将每一个声明的包解析为 Spec 结构体并返回。
//
// 字段复用说明：
// 复用 Indirect 字段区分依赖类型：开发依赖、对等依赖、可选依赖均标记为 true；
// 以此实现统一过滤“仅生产环境依赖”的查询能力，无需额外新增字段。
// 复用 Replace 字段存储依赖所属区块名称（作为标签）：生产依赖该字段为空，
// 此举避免为单一生态单独扩展结构体，控制结构复杂度。
//
// 版本规则：
// 版本号保留原始字符串，不对 npm 语义化版本范围（^、~、>=、< 等）做标准化转换。
// 原因：package.json 仅声明版本范围，实际锁定版本存放在锁文件中；
// 后续可单独解析 package-lock.json、pnpm-lock.yaml 等文件，替换为最终确定版本。
func ParsePackageJSON(source []byte) []Spec {
	if len(source) == 0 {
		return nil
	}
	var manifest struct {
		Dependencies         map[string]string `json:"dependencies"`
		DevDependencies      map[string]string `json:"devDependencies"`
		PeerDependencies     map[string]string `json:"peerDependencies"`
		OptionalDependencies map[string]string `json:"optionalDependencies"`
	}
	if err := json.Unmarshal(source, &manifest); err != nil {
		return nil
	}
	var specs []Spec
	specs = append(specs, packageJSONBlock(manifest.Dependencies, "")...)
	specs = append(specs, packageJSONBlock(manifest.DevDependencies, "dev")...)
	specs = append(specs, packageJSONBlock(manifest.PeerDependencies, "peer")...)
	specs = append(specs, packageJSONBlock(manifest.OptionalDependencies, "optional")...)
	return specs
}

// ParseNpmAlias 解析 NPM 别名依赖，提取真实包名
// NPM 支持通过 npm: 前缀为依赖设置别名，格式示例：
// "shared":  "npm:@acme/shared-lib@1.4.0"  → 真实包名：@acme/shared-lib
// "lodash4": "npm:lodash@4.17.21"          → 真实包名：lodash
// "left":    "npm:left-pad"                → 真实包名：left-pad（无版本号）
//
// 规则说明：
// 1. 真实包名支持带作用域格式 @scope/name，也支持普通包名
// 2. 字符串**不含 npm: 前缀**、或解析后真实名称为空时，返回 ok = false
func ParseNpmAlias(value string) (realName string, ok bool) {
	const prefix = "npm:"
	if !strings.HasPrefix(value, prefix) {
		return "", false
	}
	rest := value[len(prefix):]
	if rest == "" {
		return "", false
	}
	// 去除尾部的@version。开头的@属于包作用域（如@acme/shared-lib），
	// 因此从第二个字节开始查找版本分隔符@——下标0的字符永远不会作为版本分隔符。
	name := rest
	if at := strings.Index(rest[1:], "@"); at >= 0 {
		name = rest[:at+1]
	}
	if name == "" {
		return "", false
	}
	return name, true
}

// packageJSONBlock 解析单个依赖区块，批量生成依赖描述结构体
// deps：当前区块下的包名-版本映射
// kind：依赖类型标识（devDependencies/peerDependencies/optionalDependencies，生产依赖为空）
// 返回按包名字典序排序后的依赖列表
func packageJSONBlock(deps map[string]string, kind string) []Spec {
	if len(deps) == 0 {
		return nil
	}
	out := make([]Spec, 0, len(deps))
	for name, version := range deps {
		spec := Spec{
			Ecosystem: "npm",      // 标记所属生态为 npm
			Path:      name,       // 依赖包对外声明名称
			Version:   version,    // 原始版本字符串（保留npm版本范围语法）
			Indirect:  kind != "", // 间接? 非生产依赖标记为间接依赖
			Replace:   kind,       // dev/peer/optional，生产环境使用 ""
		}
		// 解析npm别名依赖，提取真实包名并赋值到别名字段
		if alias, ok := ParseNpmAlias(version); ok {
			spec.Alias = alias
		}
		out = append(out, spec)
	}
	// 固定输出顺序：JSON字典遍历顺序随机，此处按包名字典序排序
	// 业务逻辑不依赖顺序，但单元测试要求结果可复现、顺序稳定
	// 每个区块的稳定顺序 — JSON JSON 映射迭代是随机的，
	// 下游消费者（BuildGraphArtifactsifactsifacts 去重、 LinkImports 中的前缀排序）可以容忍任意顺序，但测试需要确定性。
	sort.Slice(out, func(i, j int) bool {
		return out[i].Path < out[j].Path
	})
	return out
}

// ParsePackageLockJSON 解析 NPM v2/v3 版本的 package-lock.json 锁文件
// 读取文件内 packages 节点映射数据，为每个包生成对应的依赖描述结构体，并填充实际锁定版本。
// 锁文件记录了安装阶段最终确定的具体版本，相比 package.json 中的语义版本范围，
// 更适合用于查询校验指定版本包是否仍在项目中使用。
//
// 暂不兼容 v1 版本锁文件：该版本顶层为 dependencies 节点、无 packages 节点，
// 目前在现代 NPM 生态中使用较少，单独解析会造成大量逻辑冗余。
// 可通过文件中的 lockfileVersion 字段区分版本，后续有需求再新增分支适配 v1 格式。
//
// packages 节点下空字符串键代表当前根项目自身，解析时直接跳过，
// 与 ParsePackageJSON 逻辑保持一致，不生成项目自身引用。
// 生产依赖/开发依赖区分规则沿用现有约定：开发依赖标记 Replace="dev"，其余均视为生产依赖。
func ParsePackageLockJSON(source []byte) []Spec {
	if len(source) == 0 {
		return nil
	}
	var manifest struct {
		LockfileVersion int `json:"lockfileVersion"`
		Packages        map[string]struct {
			Version  string `json:"version"`
			Dev      bool   `json:"dev"`
			Optional bool   `json:"optional"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(source, &manifest); err != nil {
		return nil
	}
	if manifest.LockfileVersion < 2 {
		// v1 lockfiles use a different shape we don't handle yet.
		return nil
	}
	specs := make([]Spec, 0, len(manifest.Packages))
	for key, entry := range manifest.Packages {
		if key == "" {
			// The root project's own manifest entry — skip.
			continue
		}
		// 键名格式为 node_modules/包名；
		// 作用域包格式为 node_modules/作用域/包名；
		// 多层嵌套依赖则为 node_modules/foo/node_modules/bar。
		// 解析时移除前缀 node_modules/，将剩余部分直接作为包名。
		// 保留完整嵌套路径，以此区分不同版本、同名但路径不同的依赖项。
		name := strings.TrimPrefix(key, "node_modules/")
		if name == "" || entry.Version == "" {
			continue
		}
		spec := Spec{
			Ecosystem: "npm",
			Path:      name,
			Version:   entry.Version,
		}
		switch {
		case entry.Dev:
			spec.Indirect = true
			spec.Replace = "dev"
		case entry.Optional:
			spec.Indirect = true
			spec.Replace = "optional"
		}
		specs = append(specs, spec)
	}
	sort.Slice(specs, func(i, j int) bool {
		return specs[i].Path < specs[j].Path
	})
	return specs
}
