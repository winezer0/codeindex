// Package repodetect 从仓库根路径自动推导 repoPrefix（仓库隔离前缀）。
//
// 探测优先级（高 → 低）：
//  1. Git remote origin URL（最可信，反映真实仓库身份）
//  2. go.mod module 声明路径（Go 项目的标准标识）
//  3. package.json name 字段（npm 项目的包名）
//  4. Cargo.toml package.name 字段（Rust 项目的包名）
//  5. 目录名（兜底，取绝对路径的最后一段）
//
// 多仓库模式：当根路径是 package manager workspace 时，
// DetectMultiRepos 展开为多个 RepoConfig，每个成员自动推导独立前缀。
package repodetect

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/precontext/modules"
)

// RepoInfo 单个仓库的发现信息。
type RepoInfo struct {
	// RootPath 仓库根目录绝对路径。
	RootPath string `json:"root_path"`
	// RepoPrefix 自动推导的仓库隔离前缀。
	// 当用户显式传入时，以用户传入值为准。
	RepoPrefix string `json:"repo_prefix"`
	// WorkspaceID 所属 workspace 标识（monorepo 展开时填充）。
	WorkspaceID string `json:"workspace_id,omitempty"`
}

// DetectResult 自动发现结果。
type DetectResult struct {
	// Repos 仓库列表。len=1 为单仓库，len>1 为多仓库。
	Repos []RepoInfo `json:"repos"`
	// IsWorkspace 标记是否作为 workspace 多仓库展开。
	IsWorkspace bool `json:"is_workspace"`
}

// DetectRepo 探测单仓库的 repoPrefix。
// 探测顺序：git remote → go.mod → package.json → Cargo.toml → dirname。
func DetectRepo(absRoot string) (string, error) {
	if absRoot == "" {
		return "", nil
	}

	// 1. Git remote origin URL
	if prefix, err := detectGitRemote(absRoot); err == nil && prefix != "" {
		return prefix, nil
	}

	// 2. go.mod module 路径
	if prefix := detectGoModule(absRoot); prefix != "" {
		return prefix, nil
	}

	// 3. package.json name
	if prefix := detectPackageJSONName(absRoot); prefix != "" {
		return prefix, nil
	}

	// 4. Cargo.toml package.name
	if prefix := detectCargoName(absRoot); prefix != "" {
		return prefix, nil
	}

	// 5. Fallback: 目录名
	return filepath.Base(absRoot), nil
}

// DetectMultiRepos 探测仓库布局，自动展开 workspace monorepo 为多仓库列表。
// 非 workspace 仓库返回单元素列表。
func DetectMultiRepos(absRoot string) (*DetectResult, error) {
	if absRoot == "" {
		return &DetectResult{}, nil
	}

	// 检查是否是 workspace 根目录
	ws := modules.DetectWorkspace(absRoot)

	if ws == nil {
		// 非 workspace → 单仓库
		prefix, err := DetectRepo(absRoot)
		if err != nil {
			return nil, err
		}
		return &DetectResult{
			Repos: []RepoInfo{{
				RootPath:   absRoot,
				RepoPrefix: prefix,
			}},
			IsWorkspace: false,
		}, nil
	}

	// 是 workspace → 展开成员
	members := modules.ResolveWorkspaceMembers(absRoot, ws)
	if len(members) <= 1 {
		// 有效成员 ≤1，按单仓库处理
		prefix, err := DetectRepo(absRoot)
		if err != nil {
			return nil, err
		}
		return &DetectResult{
			Repos: []RepoInfo{{
				RootPath:    absRoot,
				RepoPrefix:  prefix,
				WorkspaceID: filepath.Base(absRoot),
			}},
			IsWorkspace: false,
		}, nil
	}

	// 展开为多仓库
	workspaceName := filepath.Base(absRoot)
	repos := make([]RepoInfo, 0, len(members))
	for _, m := range members {
		absPath := filepath.Join(absRoot, filepath.FromSlash(m.Dir))
		prefix := deriveMemberPrefix(m, absPath)

		repos = append(repos, RepoInfo{
			RootPath:    absPath,
			RepoPrefix:  prefix,
			WorkspaceID: workspaceName,
		})
	}

	return &DetectResult{
		Repos:       repos,
		IsWorkspace: true,
	}, nil
}

// deriveMemberPrefix 从 workspace 成员推导其独立 repoPrefix。
// 优先从成员的 manifest 文件读取 name，回退到目录名。
func deriveMemberPrefix(m modules.WorkspaceMember, absPath string) string {
	// 尝试从成员的 package.json name 字段获取
	if pkgJSONPath := filepath.Join(absPath, "package.json"); fileExists(pkgJSONPath) {
		if name := readPackageJSONName(pkgJSONPath); name != "" {
			return name
		}
	}

	// 尝试从成员的 Cargo.toml package.name 字段获取
	if cargoPath := filepath.Join(absPath, "Cargo.toml"); fileExists(cargoPath) {
		if name := readCargoName(cargoPath); name != "" {
			return name
		}
	}

	// 回退到目录名
	return filepath.Base(m.Dir)
}

// --- 各探测来源实现 ----------------------------------------------------------

// detectGitRemote 执行 git remote get-url origin 并解析为 repoPrefix。
// git 命令不可用或非 git 仓库时静默返回空字符串。
func detectGitRemote(absRoot string) (string, error) {
	cmd := exec.Command("git", "-C", absRoot, "remote", "get-url", "origin")
	out, err := cmd.Output()
	if err != nil {
		return "", nil // 静默降级
	}
	raw := strings.TrimSpace(string(out))
	if raw == "" {
		return "", nil
	}
	return parseGitRemote(raw), nil
}

// parseGitRemote 将 git remote URL 解析为 org/repo 形式。
// 支持的 URL 格式：
//
//	https://github.com/org/repo.git        → org/repo
//	git@github.com:org/repo.git             → org/repo
//	ssh://git@github.com/org/repo.git       → org/repo
//	ssh://git@github.com:22/org/repo.git    → org/repo
func parseGitRemote(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	// 移除 trailing .git
	raw = strings.TrimSuffix(raw, ".git")

	// 1. 标准 URL 协议格式：ssh:// http:// https:// git:// git+ssh://
	for _, prefix := range []string{"git+ssh://", "git+https://", "ssh://", "https://", "http://", "git://"} {
		if strings.HasPrefix(raw, prefix) {
			rest := raw[len(prefix):]
			// 移除 user@ 部分
			if atIdx := strings.Index(rest, "@"); atIdx >= 0 {
				rest = rest[atIdx+1:]
			}
			// 移除 host:port 部分（遇到第一个 / 为止）
			if slashIdx := strings.Index(rest, "/"); slashIdx >= 0 {
				rest = rest[slashIdx+1:]
				// 取最后两段 path
				parts := strings.Split(rest, "/")
				if len(parts) >= 2 {
					return strings.Join(parts[len(parts)-2:], "/")
				}
				return rest
			}
			return rest
		}
	}

	// 2. SCP 风格 git@github.com:org/repo
	if colonIdx := strings.Index(raw, ":"); colonIdx >= 0 {
		// 替换 : 为 / 并移除 user@ 部分
		scp := raw[:colonIdx] + "/" + raw[colonIdx+1:]
		if atIdx := strings.Index(scp, "@"); atIdx >= 0 {
			scp = scp[atIdx+1:]
		}
		parts := strings.Split(scp, "/")
		if len(parts) >= 2 {
			return strings.Join(parts[len(parts)-2:], "/")
		}
		return scp
	}

	// 3. 裸路径（较少见）
	parts := strings.Split(raw, "/")
	if len(parts) >= 2 {
		return strings.Join(parts[len(parts)-2:], "/")
	}
	return raw
}

// detectGoModule 从 go.mod 提取 module 路径。
func detectGoModule(absRoot string) string {
	data, err := os.ReadFile(filepath.Join(absRoot, "go.mod"))
	if err != nil {
		return ""
	}
	for _, line := range bytes.Split(data, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if bytes.HasPrefix(line, []byte("module ")) {
			return string(bytes.TrimSpace(bytes.TrimPrefix(line, []byte("module "))))
		}
	}
	return ""
}

// detectPackageJSONName 从 package.json 读取 name 字段。
func detectPackageJSONName(absRoot string) string {
	return readPackageJSONName(filepath.Join(absRoot, "package.json"))
}

// readPackageJSONName 读取 package.json 的 name 字段。
func readPackageJSONName(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var manifest struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return ""
	}
	return manifest.Name
}

// detectCargoName 从 Cargo.toml 读取 package.name 字段。
func detectCargoName(absRoot string) string {
	return readCargoName(filepath.Join(absRoot, "Cargo.toml"))
}

// readCargoName 读取 Cargo.toml 的 package.name 字段。
func readCargoName(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	// 逐行扫描 [package] 下的 name = "xxx"
	lines := bytes.Split(data, []byte("\n"))
	inPackage := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(string(line))
		if trimmed == "[package]" {
			inPackage = true
			continue
		}
		if inPackage && strings.HasPrefix(trimmed, "[") {
			inPackage = false
			continue
		}
		if inPackage && strings.HasPrefix(trimmed, "name") {
			// name = "xxx" 或 name = 'xxx'
			if eqIdx := strings.Index(trimmed, "="); eqIdx >= 0 {
				val := strings.TrimSpace(trimmed[eqIdx+1:])
				val = strings.Trim(val, "\"'")
				if val != "" {
					return val
				}
			}
		}
	}
	return ""
}

// fileExists 检查文件是否存在。
func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
