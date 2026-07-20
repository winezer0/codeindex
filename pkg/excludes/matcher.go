package excludes

import (
	"path/filepath"
	"strings"

	ignore "github.com/sabhiram/go-gitignore"
	"github.com/winezer0/codeindex/pkg/pathkey"
)

// Matcher 测试路径是否应被排除在索引/监听之外。
// 构建后可安全并发读取。
type Matcher struct {
	ign      *ignore.GitIgnore
	patterns []string
}

// NewMatcher 编译给定的模式列表为一个 Matcher。nil/空列表是合法的，且不会匹配任何内容。
//
// 模式会被转换为 Unicode NFC 格式，以便命名非 ASCII 目录的模式
// 能够匹配文件系统遍历产生的任意 Unicode 形式的路径 —— MatchRel 在测试前也会
// 将候选路径转换为相同格式。
func NewMatcher(patterns []string) *Matcher {
	cleaned := make([]string, 0, len(patterns))
	for _, p := range patterns {
		p = strings.TrimSpace(p)
		if p == "" || strings.HasPrefix(p, "#") {
			continue
		}
		cleaned = append(cleaned, pathkey.Normalize(p))
	}
	return &Matcher{
		ign:      ignore.CompileIgnoreLines(cleaned...),
		patterns: cleaned,
	}
}

// Patterns 返回清理后的模式列表（已移除空行和注释）。
func (m *Matcher) Patterns() []string {
	if m == nil {
		return nil
	}
	out := make([]string, len(m.patterns))
	copy(out, m.patterns)
	return out
}

// MatchRel 报告一个仓库根目录相对路径是否被排除。
// 路径分隔符会被规范化为正斜杠，路径也会在匹配前转换为 Unicode NFC ——
// 与 NewMatcher 规范化模式的方式一致 —— 因此无论操作系统提供的是分解形式（macOS NFD）
// 还是预组合形式（Linux / git NFC），非 ASCII 路径组件都能与其模式正确比较。
func (m *Matcher) MatchRel(relPath string) bool {
	if m == nil || m.ign == nil {
		return false
	}
	rel := pathkey.Normalize(filepath.ToSlash(relPath))
	rel = strings.TrimPrefix(rel, "./")
	if rel == "" || rel == "." {
		return false
	}
	return m.ign.MatchesPath(rel)
}

// MatchAbs 报告 root 下的一个绝对路径是否被排除。
// 如果路径不在 root 下则返回 false。
func (m *Matcher) MatchAbs(absPath, root string) bool {
	return m.MatchAbsDir(absPath, root, false)
}

// MatchAbsDir 报告 root 下的一个绝对路径是否被排除。
// 当 isDir 为 true 时，路径被视为目录，因此尾部带斜杠的模式（如 "build/"）
// 会匹配目录自身 —— 让调用者可以剪除整个子树而无需逐一遍历每个文件重新测试。
// 如果路径不在 root 下则返回 false。
func (m *Matcher) MatchAbsDir(absPath, root string, isDir bool) bool {
	if m == nil || m.ign == nil {
		return false
	}
	rel, err := filepath.Rel(root, absPath)
	if err != nil {
		return false
	}
	if isDir {
		rel += "/"
	}
	return m.MatchRel(rel)
}
