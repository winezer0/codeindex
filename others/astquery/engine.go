// Package astquery 是 `search_ast` MCP 工具背后的结构化代码搜索引擎。
// 它对已索引的文件运行 tree-sitter 模式查询（原始 S-expression 或
// 捆绑的命名探测器之一），并返回每个匹配项，其中包含来自图的封闭符号、
// 捕获的节点和探测器元数据。
//
// 该包有意设计为图感知：结果携带 `SymbolID` 字段，以便调用者可以直接链接到
// `find_usages`、`verify_change` 或 `apply_code_action`，无需第二次图遍历。
// 同一枚硬币的预过滤侧在调用者身上 — MCP 包装器决定将哪些（文件，语言）目标
// 交给引擎，在引擎花费一次 tree-sitter 解析之前，通过仓库/项目/社区/变动/
// 扇入/路径前缀来确定范围。这种两层拆分使 astquery 可独立测试（无图依赖），
// 同时仍然让包装器利用 ast-grep 无法表达的图谓词。
package astquery

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"

	"github.com/winezer0/parser/prequery"
	sitter "github.com/winezer0/parser/tsitter"
)

// Target 将引擎指向一个已索引的文件。需要磁盘路径（用于解析）和
// 带仓库前缀的图路径（用于结果丰富化和 SymbolLookup），
// 因为图使用仓库相对 ID，而文件系统使用绝对路径。
type Target struct {
	AbsPath   string
	GraphPath string
	Language  string
}

// SymbolLookup 在图表相对文件的基于1的行上解析封闭函数/方法/闭包。
// MCP 层将此连接到 `*graph.Graph`；测试可以传递存根。
// 返回空字符串是可以的 — 匹配项在没有符号丰富的情况下直接发送。
type SymbolLookup func(graphPath string, line int) (symbolID, symbolName string)

// LanguageResolver 将语言名称（存储在 KindFile 节点上的 "go"、"python"、"typescript" 等）
// 映射到其 tree-sitter 绑定。引擎附带一个默认解析器，涵盖捆绑探测器使用的语言；
// 消费者可以传递扩展解析器以支持对 Gortex 索引的任何语言进行原始模式查询。
type LanguageResolver func(name string) *sitter.Language

// Options 是引擎的运行旋钮。必须设置 Pattern 或 Detector（异或）；
// 两者都为空时引擎不会发明探测器。
type Options struct {
	// Pattern is a raw tree-sitter S-expression query. Used when
	// Detector is empty. The pattern's language is inferred from
	// each Target's Language field — one compiled query per
	// distinct (pattern, language) pair, cached for the run.
	Pattern string

	// Detector is the name of a bundled detector. When set, Pattern
	// and Language are ignored; the engine picks the per-language
	// pattern from the detector definition.
	Detector string

	// Language pre-filters Targets when Pattern is set: only
	// targets whose Language matches this string are processed.
	// Empty = no language filter.
	Language string

	// Targets is the file set to scan. The MCP wrapper builds this
	// from the graph after applying scope predicates (repo /
	// project / community / fan-in / churn / path-prefix); the
	// engine itself does no graph walk.
	Targets []Target

	// SymbolLookup is consulted after a match to enrich the row
	// with the enclosing function. Optional; nil leaves SymbolID
	// blank.
	SymbolLookup SymbolLookup

	// Resolver maps language names to tree-sitter bindings.
	// Required for both raw-pattern and detector runs (a detector's
	// per-language patterns still need the binding to compile).
	// Pass DefaultLanguageResolver for the bundled set.
	Resolver LanguageResolver

	// Limit caps the total returned matches. 0 means use Default.
	Limit int

	// MaxMatchText truncates each row's `MatchText` to this many
	// bytes (utf-8 safe — we cut on rune boundaries). 0 → 200.
	MaxMatchText int

	// ExcludeTests drops matches whose target file path looks like
	// a test (per IsTestPath). Detectors default this to true; raw
	// patterns default to false because the user typed the query.
	ExcludeTests bool

	// Concurrency caps the worker pool. 0 → runtime.GOMAXPROCS(0).
	Concurrency int
}

// Match 是单次命中。字段故意保持扁平，以便 MCP 层可以将它们交给
// 标准线格式编码器而无需转换。
type Match struct {
	File       string            `json:"file"`
	Line       int               `json:"line"`
	EndLine    int               `json:"end_line"`
	Column     int               `json:"column"`
	EndCol     int               `json:"end_col"`
	SymbolID   string            `json:"symbol_id,omitempty"`
	SymbolName string            `json:"symbol_name,omitempty"`
	Detector   string            `json:"detector,omitempty"`
	Severity   string            `json:"severity,omitempty"`
	Language   string            `json:"language"`
	Text       string            `json:"text"`
	Captures   map[string]string `json:"captures,omitempty"`
}

// Result 包装匹配列表与摘要计数。当 Limit 截断响应时设置 `Truncated` —
// 用于 MCP 层决定是否显示"缩小过滤范围"提示。
type Result struct {
	Matches     []Match  `json:"matches"`
	Total       int      `json:"total"`
	Truncated   bool     `json:"truncated,omitempty"`
	FilesWalked int      `json:"files_walked"`
	Errors      []string `json:"errors,omitempty"`
}

const (
	defaultLimit        = 50
	defaultMaxMatchText = 200
	defaultMaxFileSize  = 4 * 1024 * 1024
)

var errNoQuery = errors.New("astquery: pattern or detector is required")

// Run 在所有 Targets 上执行配置的查询并返回组装的 Result。
// 该函数可以安全地并发调用。
//
// 编译策略：每个（模式，语言）对通过保留在本地缓存中的每种语言
// `*parser.PreparedQuery` 实例为本次运行编译一次。Run 返回后缓存被关闭，
// 因此我们不会在运行之间泄漏 C 资源。
func Run(ctx context.Context, opts Options) (Result, error) {
	if opts.Pattern == "" && opts.Detector == "" {
		return Result{}, errNoQuery
	}
	if opts.Resolver == nil {
		opts.Resolver = DefaultLanguageResolver
	}
	if opts.Limit <= 0 {
		opts.Limit = defaultLimit
	}
	if opts.MaxMatchText <= 0 {
		opts.MaxMatchText = defaultMaxMatchText
	}
	if opts.Concurrency <= 0 {
		opts.Concurrency = runtime.GOMAXPROCS(0)
	}

	plan, err := buildPlan(opts)
	if err != nil {
		return Result{}, err
	}
	defer plan.close()

	if len(plan.targets) == 0 {
		return Result{}, nil
	}

	jobs := make(chan Target, len(plan.targets))
	results := make(chan []Match, opts.Concurrency)
	errCh := make(chan string, opts.Concurrency)

	var wg sync.WaitGroup
	for i := 0; i < opts.Concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for t := range jobs {
				if ctx.Err() != nil {
					return
				}
				m, e := plan.runTarget(ctx, t, opts)
				if e != nil {
					select {
					case errCh <- fmt.Sprintf("%s: %v", t.GraphPath, e):
					default:
					}
				}
				if len(m) > 0 {
					results <- m
				}
			}
		}()
	}

	go func() {
		for _, t := range plan.targets {
			jobs <- t
		}
		close(jobs)
		wg.Wait()
		close(results)
		close(errCh)
	}()

	out := Result{FilesWalked: len(plan.targets)}
	for batch := range results {
		out.Matches = append(out.Matches, batch...)
	}
	for e := range errCh {
		out.Errors = append(out.Errors, e)
	}

	// Stable order: by file then line. Important for golden tests
	// and for agent UX (consistent listings across reruns).
	sort.Slice(out.Matches, func(i, j int) bool {
		if out.Matches[i].File != out.Matches[j].File {
			return out.Matches[i].File < out.Matches[j].File
		}
		return out.Matches[i].Line < out.Matches[j].Line
	})

	out.Total = len(out.Matches)
	if out.Total > opts.Limit {
		out.Matches = out.Matches[:opts.Limit]
		out.Truncated = true
	}
	return out, ctx.Err()
}

// plan 是每次运行的状态：每种语言一个编译的查询，按 Language 和 ExcludeTests
// 过滤的目标列表，以及探测器定义（如果有）。
type plan struct {
	queries  map[string]*prequery.PreparedQuery
	detector *Detector
	targets  []Target
	pattern  string
}

func buildPlan(opts Options) (*plan, error) {
	p := &plan{queries: make(map[string]*prequery.PreparedQuery)}

	// Detector mode: ignore Pattern + Language; the detector's
	// per-language map drives both query compilation and target
	// filtering.
	if opts.Detector != "" {
		d, ok := lookupDetector(opts.Detector)
		if !ok {
			return nil, fmt.Errorf("astquery: unknown detector %q (call ListDetectors to enumerate)", opts.Detector)
		}
		p.detector = d
		for _, t := range opts.Targets {
			if _, has := d.Languages[t.Language]; !has {
				continue
			}
			if (opts.ExcludeTests || d.ExcludeTests) && IsTestPath(t.AbsPath) {
				continue
			}
			p.targets = append(p.targets, t)
		}
		// Compile one query per language used by the detector,
		// but only languages that actually have targets — saves
		// CGO compile cost when the index is monolingual.
		used := make(map[string]bool)
		for _, t := range p.targets {
			used[t.Language] = true
		}
		for lang := range used {
			pat, ok := d.Languages[lang]
			if !ok {
				continue
			}
			tsLang := opts.Resolver(lang)
			if tsLang == nil {
				continue
			}
			q, err := prequery.NewPreparedQuery(pat, tsLang)
			if err != nil {
				p.close()
				return nil, fmt.Errorf("astquery: detector %q has invalid pattern for language %q: %w", d.Name, lang, err)
			}
			p.queries[lang] = q
		}
		return p, nil
	}

	// Raw-pattern mode: one query, one language.
	p.pattern = opts.Pattern
	for _, t := range opts.Targets {
		if opts.Language != "" && t.Language != opts.Language {
			continue
		}
		if opts.ExcludeTests && IsTestPath(t.AbsPath) {
			continue
		}
		p.targets = append(p.targets, t)
	}
	used := make(map[string]bool)
	for _, t := range p.targets {
		used[t.Language] = true
	}
	for lang := range used {
		tsLang := opts.Resolver(lang)
		if tsLang == nil {
			continue
		}
		q, err := prequery.NewPreparedQuery(opts.Pattern, tsLang)
		if err != nil {
			p.close()
			return nil, fmt.Errorf("astquery: pattern compile (lang=%s): %w", lang, err)
		}
		p.queries[lang] = q
	}
	if len(p.queries) == 0 {
		return p, nil
	}
	return p, nil
}

func (p *plan) close() {
	for _, q := range p.queries {
		q.Close()
	}
	p.queries = nil
}

func (p *plan) runTarget(ctx context.Context, t Target, opts Options) ([]Match, error) {
	src, err := readBoundedFile(t.AbsPath, defaultMaxFileSize)
	if err != nil {
		return nil, err
	}
	return p.runBytes(ctx, t, opts, src)
}

func (p *plan) runBytes(_ context.Context, t Target, opts Options, src []byte) ([]Match, error) {
	q := p.queries[t.Language]
	if q == nil {
		return nil, nil
	}

	tsLang := opts.Resolver(t.Language)
	if tsLang == nil {
		return nil, fmt.Errorf("no tree-sitter binding for language %q", t.Language)
	}
	tree, err := prequery.ParseFile(src, tsLang)
	if err != nil {
		return nil, err
	}
	defer tree.Close()

	hits := prequery.RunPrepared(q, tree.RootNode(), src)
	if len(hits) == 0 {
		return nil, nil
	}

	out := make([]Match, 0, len(hits))
	for _, h := range hits {
		// Prefer a "@match" capture as the row's anchor; fall back
		// to the largest captured node when the user didn't tag
		// one. This matches ast-grep's convention without making
		// every detector spell @match explicitly.
		anchor := pickAnchor(h.Captures)
		if anchor == nil {
			continue
		}
		text := truncateRune(anchor.Text, opts.MaxMatchText)
		caps := make(map[string]string, len(h.Captures))
		for name, cn := range h.Captures {
			if name == "match" {
				continue
			}
			caps[name] = truncateRune(cn.Text, opts.MaxMatchText)
		}
		m := Match{
			File:     t.GraphPath,
			Line:     anchor.StartLine + 1,
			EndLine:  anchor.EndLine + 1,
			Column:   anchor.StartCol,
			EndCol:   anchor.EndCol,
			Language: t.Language,
			Text:     text,
			Captures: caps,
		}
		if p.detector != nil {
			m.Detector = p.detector.Name
			m.Severity = p.detector.Severity
			if p.detector.PostFilter != nil && !p.detector.PostFilter(h, src) {
				continue
			}
		}
		if opts.SymbolLookup != nil {
			m.SymbolID, m.SymbolName = opts.SymbolLookup(t.GraphPath, m.Line)
		}
		out = append(out, m)
	}
	return out, nil
}

// pickAnchor 选择最有用的捕获作为结果的锚点。
// 优先级：显式的 `@match` 捕获 > 最长的捕获跨度。
// 回退对于只定义语义捕获而从不显式 `@match` 的探测器很重要。
func pickAnchor(caps map[string]*prequery.CapturedNode) *prequery.CapturedNode {
	if m, ok := caps["match"]; ok {
		return m
	}
	var best *prequery.CapturedNode
	bestLen := -1
	for _, c := range caps {
		l := len(c.Text)
		if l > bestLen {
			best = c
			bestLen = l
		}
	}
	return best
}

func readBoundedFile(path string, maxBytes int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if st.Size() > maxBytes {
		return nil, fmt.Errorf("file too large (%d bytes; cap %d)", st.Size(), maxBytes)
	}
	buf := make([]byte, st.Size())
	if _, err := f.Read(buf); err != nil && st.Size() != 0 {
		return nil, err
	}
	return buf, nil
}

// truncateRune 将 s 截断到落在 UTF-8 边界上的前 n 个字节。
// 当截断实际发生时附加"…"，以便消费者不会将截断的结果误认为是完整的。
func truncateRune(s string, n int) string {
	if len(s) <= n {
		return s
	}
	// Walk back to a rune start.
	for n > 0 && (s[n]&0xC0) == 0x80 {
		n--
	}
	return s[:n] + "…"
}

// RunOnSource 对内存中的源代码字节执行一次查询，无需触碰文件系统。
// 适用于单元测试、"提交前 lint 此缓冲区"的用户体验，以及任何已经拥有字节的调用者。
// 该函数构建一个 Plan，其中包含一个合成 Target，其 GraphPath 等于 filePath；
// 当调用者不关心时传递空的 filePath。
//
// Limit / MaxMatchText / ExcludeTests 都被遵守。SymbolLookup 也被遵守，
// 因此传入图的调用者仍然可以为缓冲区端 lint 获取封闭符号丰富。
func RunOnSource(ctx context.Context, opts Options, filePath, language string, src []byte) (Result, error) {
	if opts.Pattern == "" && opts.Detector == "" {
		return Result{}, errNoQuery
	}
	if opts.Resolver == nil {
		opts.Resolver = DefaultLanguageResolver
	}
	if opts.Limit <= 0 {
		opts.Limit = defaultLimit
	}
	if opts.MaxMatchText <= 0 {
		opts.MaxMatchText = defaultMaxMatchText
	}
	target := Target{
		AbsPath:   filePath,
		GraphPath: filePath,
		Language:  language,
	}
	opts.Targets = []Target{target}
	plan, err := buildPlan(opts)
	if err != nil {
		return Result{}, err
	}
	defer plan.close()

	matches, runErr := plan.runBytes(ctx, target, opts, src)
	out := Result{FilesWalked: 1}
	if runErr != nil {
		out.Errors = []string{fmt.Sprintf("%s: %v", filePath, runErr)}
	}
	out.Matches = matches
	out.Total = len(matches)
	if out.Total > opts.Limit {
		out.Matches = out.Matches[:opts.Limit]
		out.Truncated = true
	}
	return out, nil
}

// IsTestPath 在文件路径看起来像 Gortex 识别的任何约定下的测试时返回 true。
// 该列表有意保持保守；假阴性（我们无法识别的测试）会发送代理可以丢弃的匹配项，
// 这比误报（跳过名称中恰好有"test"的生成代码）好得多。
func IsTestPath(absPath string) bool {
	base := filepath.Base(absPath)
	dir := filepath.ToSlash(filepath.Dir(absPath))
	switch {
	case strings.HasSuffix(base, "_test.go"):
		return true
	case strings.HasSuffix(base, ".test.ts"), strings.HasSuffix(base, ".test.tsx"),
		strings.HasSuffix(base, ".test.js"), strings.HasSuffix(base, ".test.jsx"),
		strings.HasSuffix(base, ".spec.ts"), strings.HasSuffix(base, ".spec.tsx"),
		strings.HasSuffix(base, ".spec.js"), strings.HasSuffix(base, ".spec.jsx"):
		return true
	case strings.HasPrefix(base, "test_") && strings.HasSuffix(base, ".py"):
		return true
	case strings.HasSuffix(base, "_test.py"):
		return true
	case strings.HasSuffix(base, "_test.rb"), strings.HasSuffix(base, "_spec.rb"):
		return true
	case strings.HasSuffix(base, "Test.java"), strings.HasSuffix(base, "Tests.java"),
		strings.HasSuffix(base, "IT.java"):
		return true
	case strings.Contains(dir, "/__tests__/") || strings.HasSuffix(dir, "/__tests__"):
		return true
	case strings.Contains(dir, "/test/") || strings.Contains(dir, "/tests/") || strings.Contains(dir, "/spec/"):
		return true
	}
	return false
}

// 编译时检查：runQuery 热路径接受一个 *parser.PreparedQuery 指针；
// 确保我们永远不会丢失引用并在我们下方强制关闭它。
// plan 拥有每个查询并在 plan.close() 中关闭它们。
var _ = prequery.RunPrepared
