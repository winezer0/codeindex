// Package query provides the AST query execution engine.
//
// 该包负责构建查询计划、解析源码、执行 tree-sitter 查询并组装结果。
package query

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

	"github.com/winezer0/codeindex/others/astquery/detector"
	"github.com/winezer0/codeindex/others/astquery/language"
	"github.com/winezer0/parser/prequery"
)

// Target describes an indexed source file to scan.
// Target 同时保存磁盘路径和图索引路径，便于结果回链。
type Target struct {
	AbsPath   string
	GraphPath string
	Language  string
}

// SymbolLookup resolves a graph path and source line to a symbol.
// 返回空字符串表示当前匹配没有对应的图符号。
type SymbolLookup func(graphPath string, line int) (symbolID, symbolName string)

// LanguageResolver maps a language name to its tree-sitter grammar。
type LanguageResolver = language.Resolver

// Options configures one query execution。
// Pattern 和 Detector 至少需要设置一个；Registry 和 LanguageResolver 可注入隔离实现。
type Options struct {
	// Pattern is a raw tree-sitter S-expression query. Used when
	// Detector is empty. The pattern's language is inferred from
	// distinct (pattern, language) pair, cached for the run.
	Pattern string

	// Detector is the name of a bundled detector. When set, Pattern
	// and Language are ignored; the engine picks the per-language
	// pattern from the detector definition.
	Detector string

	// Registry selects the detector registry. Nil uses detector.DefaultRegistry.
	Registry *detector.Registry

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
	MaxMatchText int

	// ExcludeTests drops matches whose target file path looks like
	// a test (per IsTestPath). Detectors default this to true; raw
	// patterns default to false because the user typed the query.
	ExcludeTests bool

	Concurrency int
}

// Match describes one AST query hit。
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

// Result contains all matches and execution summary information。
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

// Run executes a configured query against all targets。
func Run(ctx context.Context, opts Options) (Result, error) {
	if opts.Pattern == "" && opts.Detector == "" {
		return Result{}, errNoQuery
	}
	if opts.Resolver == nil {
		opts.Resolver = language.DefaultResolver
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

type plan struct {
	queries  map[string]*prequery.PreparedQuery
	detector *detector.Detector
	targets  []Target
	pattern  string
}

func buildPlan(opts Options) (*plan, error) {
	p := &plan{queries: make(map[string]*prequery.PreparedQuery)}

	// Detector mode: ignore Pattern + Language; the detector's
	// per-language map drives both query compilation and target
	// filtering.
	if opts.Detector != "" {
		registry := opts.Registry
		if registry == nil {
			registry = detector.DefaultRegistry
		}
		d := registry.Lookup(opts.Detector)
		if d == nil {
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

// RunOnSource executes a configured query against source bytes in memory。
func RunOnSource(ctx context.Context, opts Options, filePath, languageName string, src []byte) (Result, error) {
	if opts.Pattern == "" && opts.Detector == "" {
		return Result{}, errNoQuery
	}
	if opts.Resolver == nil {
		opts.Resolver = language.DefaultResolver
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
		Language:  languageName,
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

// 璇ュ垪琛ㄦ湁鎰忎繚鎸佷繚瀹堬紱鍋囬槾鎬э紙鎴戜滑鏃犳硶璇嗗埆鐨勬祴璇曪級浼氬彂閫佷唬鐞嗗彲浠ヤ涪寮冪殑鍖归厤椤癸紝
// IsTestPath reports whether a path belongs to a conventional test file or directory。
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

var _ = prequery.RunPrepared
