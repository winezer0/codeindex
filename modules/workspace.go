package modules

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// 包管理器工作区 指由根配置文件声明一系列子成员包的项目组织形式，
// 该概念与本项目中用于仓库分组的 WorkspaceID、跨仓库关联边相互独立。
// 目前支持三类生态的工作区解析：
//
// 1. npm / yarn：根目录 package.json，通过 workspaces 数组声明成员；
//    也兼容 Yarn 支持的对象写法 { "workspaces": { "packages": [...] } }，
//    配置项支持通配符路径或普通目录路径。
// 2. pnpm：通过 pnpm-workspace.yaml 文件，顶层 packages 列表定义工作区成员。
// 3. Cargo(Rust)：根目录 Cargo.toml，通过 [workspace] 下 members 配置成员包，
//    同时支持可选 exclude 排除列表，配置项同样支持通配符格式。
//
// 检测逻辑会先生成工作区根节点信息；再通过 ResolveWorkspaceMembers
// 结合文件系统解析通配符，得到真实的成员配置文件路径。
// 最后由 BuildWorkspaceArtifacts 生成工作区根节点，
// 并为每一个成员包生成对应的包工作区成员关联边。

// WorkspaceEcosystem 用于标识工作区根目录对应的包管理器类型，
// 该字符串同时作为虚拟根节点唯一标识的命名空间前缀。
type WorkspaceEcosystem string

const (
	// WorkspaceNPM 同时适配 npm 与 yarn 工作区。
	// 二者均基于 package.json 的 workspaces 字段实现，且通配符规则一致，因此统一使用该标识。
	WorkspaceNPM   WorkspaceEcosystem = "npm"
	WorkspacePnpm  WorkspaceEcosystem = "pnpm"
	WorkspaceCargo WorkspaceEcosystem = "cargo"
)

// WorkspaceManifest 表示已识别到的包管理器工作区根配置信息
// 包含所属包管理器类型、根配置文件相对路径、原始成员匹配规则；
// 此处仅原样读取配置规则，尚未解析通配符，需调用 ResolveWorkspaceMembers 完成展开
type WorkspaceManifest struct {
	Ecosystem WorkspaceEcosystem
	// ManifestPath 工作区根配置文件的仓库相对路径，例如 package.json、pnpm-workspace.yaml、Cargo.toml
	ManifestPath string
	// Patterns 工作区声明的成员匹配规则，支持通配符格式（如 packages/*）或普通目录路径（如 apps/web）
	Patterns []string
	// Exclude 配置需要排除的成员规则
	// 仅 Cargo 工作区的 [workspace] exclude 配置会填充该字段；npm、pnpm 无排除配置，该字段默认为空
	Exclude []string
}

// WorkspaceMember 代表解析完成后的工作区子成员包
// 存储成员包对应的配置文件仓库相对路径（即成员关联边指向的文件节点），以及成员包所在目录的仓库相对路径
type WorkspaceMember struct {
	// ManifestPath 成员包配置文件的仓库相对路径
	// npm/pnpm 对应 package.json，Cargo 对应 Cargo.toml
	ManifestPath string
	// Dir 成员包所在目录的仓库相对路径
	Dir string
}

// memberManifestName 根据工作区所属包管理器类型，返回成员包根目录对应的配置文件名
func memberManifestName(eco WorkspaceEcosystem) string {
	if eco == WorkspaceCargo {
		return "Cargo.toml"
	}
	return "package.json"
}

// DetectWorkspace 从仓库根目录依次检测各类包管理器工作区配置
// 按 npm/yarn → pnpm → Cargo 的顺序查找，返回首个识别到的工作区信息；
// 若当前仓库并非工作区根目录，则返回 nil。
// 同一仓库一般仅使用一种包管理器，因此匹配到第一个结果即终止查找。
// repoRoot 为文件系统绝对路径。
func DetectWorkspace(repoRoot string) *WorkspaceManifest {
	if repoRoot == "" {
		return nil
	}
	// npm / yarn — root package.json with a "workspaces" field.
	if src, err := os.ReadFile(filepath.Join(repoRoot, "package.json")); err == nil {
		if pats := ParsePackageJSONWorkspaces(src); len(pats) > 0 {
			return &WorkspaceManifest{
				Ecosystem:    WorkspaceNPM,
				ManifestPath: "package.json",
				Patterns:     pats,
			}
		}
	}
	// pnpm — pnpm-workspace.yaml with a `packages:` list.
	if src, err := os.ReadFile(filepath.Join(repoRoot, "pnpm-workspace.yaml")); err == nil {
		if pats := ParsePnpmWorkspaceYAML(src); len(pats) > 0 {
			return &WorkspaceManifest{
				Ecosystem:    WorkspacePnpm,
				ManifestPath: "pnpm-workspace.yaml",
				Patterns:     pats,
			}
		}
	}
	// Cargo — root Cargo.toml with a `[workspace]` table.
	if src, err := os.ReadFile(filepath.Join(repoRoot, "Cargo.toml")); err == nil {
		if members, exclude := ParseCargoWorkspace(src); len(members) > 0 {
			return &WorkspaceManifest{
				Ecosystem:    WorkspaceCargo,
				ManifestPath: "Cargo.toml",
				Patterns:     members,
				Exclude:      exclude,
			}
		}
	}
	return nil
}

// ResolveWorkspaceMembers 基于文件系统展开工作区配置中的匹配规则
// repoRoot 为仓库根目录绝对路径。遍历目录并筛选出同时满足：匹配成员规则、
// 包含对应包管理器配置文件的目录，最终封装为工作区成员对象返回。
// 支持通配符（如 packages/*）与普通目录路径两种写法，命中排除规则的目录会被剔除。
//
// 工作区根目录本身不会作为成员返回；即便配置中主动包含根目录，后续生成节点与边时也会自动跳过。
// 结果按配置文件路径排序，保证多次运行输出结果稳定一致。
func ResolveWorkspaceMembers(repoRoot string, m *WorkspaceManifest) []WorkspaceMember {
	if repoRoot == "" || m == nil {
		return nil
	}
	manifestName := memberManifestName(m.Ecosystem)
	excluded := make(map[string]struct{})
	for _, pat := range m.Exclude {
		for _, dir := range expandMemberPattern(repoRoot, pat) {
			excluded[dir] = struct{}{}
		}
	}
	seen := make(map[string]struct{})
	var members []WorkspaceMember
	for _, pat := range m.Patterns {
		for _, dir := range expandMemberPattern(repoRoot, pat) {
			if _, skip := excluded[dir]; skip {
				continue
			}
			// The root manifest's own directory (".") is the workspace
			// root, not a member of itself.
			if dir == "." {
				continue
			}
			if _, dup := seen[dir]; dup {
				continue
			}
			manifestRel := filepath.ToSlash(filepath.Join(dir, manifestName))
			// A member directory only counts when it carries the
			// ecosystem's manifest — a `packages/*` glob can match
			// non-package directories (docs, fixtures) that should
			// not become graph members.
			if !fileExists(filepath.Join(repoRoot, filepath.FromSlash(manifestRel))) {
				continue
			}
			seen[dir] = struct{}{}
			members = append(members, WorkspaceMember{
				ManifestPath: manifestRel,
				Dir:          dir,
			})
		}
	}
	sort.Slice(members, func(i, j int) bool {
		return members[i].ManifestPath < members[j].ManifestPath
	})
	return members
}

// expandMemberPattern 解析单条成员匹配规则，返回所有匹配的仓库相对目录路径
// 不含通配符则按纯目录路径处理；包含 *、?、[ 等通配符时，通过文件系统通配匹配展开
// 仅筛选目录类型，返回路径统一使用斜杠分隔且为仓库相对路径，根目录以 "." 表示
func expandMemberPattern(repoRoot, pattern string) []string {
	pattern = strings.TrimSpace(pattern)
	if pattern == "" {
		return nil
	}
	// Normalise to forward slashes and strip a trailing slash so
	// `packages/` and `packages` behave identically.
	pattern = strings.TrimSuffix(filepath.ToSlash(pattern), "/")
	if pattern == "" || pattern == "." {
		return []string{"."}
	}
	if !strings.ContainsAny(pattern, "*?[") {
		// Literal directory path.
		abs := filepath.Join(repoRoot, filepath.FromSlash(pattern))
		if dirExists(abs) {
			return []string{pattern}
		}
		return nil
	}
	// Glob pattern — expand against the filesystem.
	matches, err := filepath.Glob(filepath.Join(repoRoot, filepath.FromSlash(pattern)))
	if err != nil {
		return nil
	}
	var dirs []string
	for _, abs := range matches {
		if !dirExists(abs) {
			continue
		}
		rel, err := filepath.Rel(repoRoot, abs)
		if err != nil {
			continue
		}
		dirs = append(dirs, filepath.ToSlash(rel))
	}
	sort.Strings(dirs)
	return dirs
}

// WorkspaceRootNodeID 生成工作区根节点的标准唯一标识
// 统一使用 pkgws:: 作为虚拟命名空间前缀，与现有 module::、ext:: 规范保持一致。
// 组合包管理器类型+仓库相对根目录，可区分同一仓库内多个嵌套工作区（如 npm 内部嵌套 Cargo 工作区）。
func WorkspaceRootNodeID(eco WorkspaceEcosystem, rootDir string) string {
	rootDir = filepath.ToSlash(strings.TrimSpace(rootDir))
	if rootDir == "" {
		rootDir = "."
	}
	return "pkgws::" + string(eco) + ":" + rootDir
}

// BuildWorkspaceArtifacts 根据解析后的工作区信息与成员列表，生成工作区根节点和关联边
// 会创建一个虚拟的包类型根节点，并为每个成员包生成一条指向其配置文件节点的工作区成员关联边。
// 若无有效成员，则返回空值，空成员的工作区无需生成图结构数据。
//
// 根节点绑定工作区根配置文件路径，方便定位源文件；附加元数据记录所属包管理器与成员数量。
// 关联边两端均使用仓库相对路径，后续由统一方法处理多仓库前缀隔离。
func BuildWorkspaceArtifacts(m *WorkspaceManifest, members []WorkspaceMember) (*basetypes.Node, []*basetypes.Edge) {
	if m == nil || len(members) == 0 {
		return nil, nil
	}
	rootDir := filepath.ToSlash(filepath.Dir(m.ManifestPath))
	rootID := WorkspaceRootNodeID(m.Ecosystem, rootDir)
	root := &basetypes.Node{
		ID:       rootID,
		Kind:     basetypes.KindPackage,
		Name:     "workspace:" + string(m.Ecosystem),
		FilePath: filepath.ToSlash(m.ManifestPath),
		Language: manifestLanguage(m.ManifestPath),
		Meta: map[string]any{
			basetypes.MetaPackageWorkspace: true,
			basetypes.MetaEcosystem:        string(m.Ecosystem),
			basetypes.MetaManifest:         filepath.ToSlash(m.ManifestPath),
			basetypes.MetaMemberCount:      len(members),
		},
	}
	edges := make([]*basetypes.Edge, 0, len(members))
	for _, mem := range members {
		edges = append(edges, &basetypes.Edge{
			From:       rootID,
			To:         mem.ManifestPath,
			Kind:       basetypes.EdgePackageWorkspaceMember,
			SourceFile: filepath.ToSlash(m.ManifestPath),
			Origin:     basetypes.OriginASTResolved,
			Meta: map[string]any{
				basetypes.MetaEcosystem: string(m.Ecosystem),
				basetypes.MetaMemberDir: mem.Dir,
			},
		})
	}
	return root, edges
}

// cleanPatterns 对每条匹配规则去除首尾空白，并过滤空内容，同时保留原有顺序
func cleanPatterns(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, 0, len(in))
	for _, p := range in {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// unquoteYAMLScalar 移除 YAML 标量值首尾成对的单引号或双引号
// 本身无引号的内容直接原样返回
func unquoteYAMLScalar(s string) string {
	if len(s) >= 2 {
		if (s[0] == '\'' && s[len(s)-1] == '\'') || (s[0] == '"' && s[len(s)-1] == '"') {
			return s[1 : len(s)-1]
		}
	}
	return s
}

// dirExists 判断指定绝对路径是否存在且为目录
func dirExists(absPath string) bool {
	info, err := os.Stat(absPath)
	return err == nil && info.IsDir()
}

// fileExists 判断指定绝对路径是否存在且为普通文件
func fileExists(absPath string) bool {
	info, err := os.Stat(absPath)
	return err == nil && !info.IsDir()
}

// manifestLanguage 根据工作区配置文件路径返回对应的文件格式标识
// 该方法仅在当前包内使用，避免与索引器中同名工具函数产生依赖冲突
func manifestLanguage(manifestPath string) string {
	switch filepath.Base(manifestPath) {
	case "package.json":
		return "json"
	case "pnpm-workspace.yaml":
		return "yaml"
	case "Cargo.toml":
		return "toml"
	}
	return ""
}
