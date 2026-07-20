package excludes

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Hierarchical 匹配路径时沿从仓库根到路径父目录的链路，检查每级目录的忽略文件。
// 与仅读取仓库根目录的 .gitignore 处理不同，任意目录中的忽略文件都会被识别，
// 其模式锚定在包含该文件的目录 —— <root>/sub/.gortexignore 中的模式仅约束 <root>/sub 下的路径。
//
// 每个目录的忽略文件在首次请求时读取并编译一次，然后缓存。
// 因此全量索引遍历时无论目录树多深，每个目录只支付一次读取开销。
// Hierarchical 可安全并发使用。
type Hierarchical struct {
	root      string
	filenames []string

	mu    sync.RWMutex
	cache map[string]*Matcher // abs dir -> compiled matcher; nil value = directory has no ignore files
}

// NewHierarchical 构建以 root 为根的逐级目录忽略匹配器。
// filenames 是每个目录中会识别的忽略文件基名（如 ".gortexignore"）。
// 空的文件名列表产生一个不排除任何路径的匹配器。
func NewHierarchical(root string, filenames ...string) *Hierarchical {
	if abs, err := filepath.Abs(root); err == nil {
		root = abs
	}
	return &Hierarchical{
		root:      filepath.Clean(root),
		filenames: filenames,
		cache:     make(map[string]*Matcher),
	}
}

// Match 报告一个绝对路径是否被根目录与路径父目录之间的任意祖先目录中的忽略文件排除。
// 当 isDir 为 true 时，路径被视为目录，因此尾部带斜杠的模式会剪除整个子树。
// 路径在根目录之外时永远不会被排除。
func (h *Hierarchical) Match(absPath string, isDir bool) bool {
	if h == nil || len(h.filenames) == 0 {
		return false
	}
	absPath = filepath.Clean(absPath)
	rel, err := filepath.Rel(h.root, absPath)
	if err != nil {
		return false
	}
	rel = filepath.ToSlash(rel)
	if rel == "." || rel == "" || rel == ".." || strings.HasPrefix(rel, "../") {
		return false
	}

	// 将路径与根目录的忽略匹配器以及路径自身的每个祖先目录（不包括路径本身）进行测试。
	// 任何排除该路径的级别胜出；文件自身的目录不能排除文件自身。
	dir := h.root
	if h.dirMatcher(dir).MatchAbsDir(absPath, dir, isDir) {
		return true
	}
	segs := strings.Split(rel, "/")
	for _, seg := range segs[:len(segs)-1] {
		dir = filepath.Join(dir, seg)
		if h.dirMatcher(dir).MatchAbsDir(absPath, dir, isDir) {
			return true
		}
	}
	return false
}

// dirMatcher 返回一个目录的编译后忽略匹配器，在首次请求时读取并解析其忽略文件。
// 没有忽略文件（或仅有空文件）的目录会缓存一个 nil 匹配器；
// *Matcher 方法对 nil 是安全的，因此调用者无需额外判空。
func (h *Hierarchical) dirMatcher(dir string) *Matcher {
	h.mu.RLock()
	m, ok := h.cache[dir]
	h.mu.RUnlock()
	if ok {
		return m
	}

	var patterns []string
	for _, name := range h.filenames {
		patterns = append(patterns, readIgnoreFile(filepath.Join(dir, name))...)
	}
	if len(patterns) > 0 {
		m = NewMatcher(patterns)
	}

	h.mu.Lock()
	h.cache[dir] = m
	h.mu.Unlock()
	return m
}

// readIgnoreFile 读取一个忽略文件，返回其非空、非注释行作为 gitignore 语法模式。
// 文件缺失或不可读返回 nil —— 识别忽略文件是便利功能，而非硬性要求，
// 因此文件缺失或权限拒绝静默无操作。
func readIgnoreFile(path string) []string {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()

	var patterns []string
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		patterns = append(patterns, line)
	}
	return patterns
}
