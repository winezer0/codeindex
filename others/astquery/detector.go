package astquery

import (
	"sort"
	"strings"
	"sync"

	"github.com/winezer0/parser/prequery"
)

// Categories 由 SAST 及相邻规则携带。自由格式字符串 ——
// 仅有的消费者是 analyze 侧的分发器和规则审计；
// 引擎本身不依赖这些分类。
const (
	CategorySAST        = "sast"
	CategoryHygiene     = "hygiene"
	CategoryCorrectness = "correctness"
	CategoryPerformance = "performance"
	// CategoryReview 对通过 review 路径暴露的习惯用法/正确性规则（nil 解引用、
	// 检查后操作、n-plus-one、逻辑错误）进行分组。与 hygiene 保持区分，以便这些规则
	// 携带 error/warning 严重级别，并馈送到更高一层运行的图接地后处理阶段
	//（探测器本身保持纯 AST）。
	CategoryReview = "review"
)

// Detector 是一个命名的结构化规则。Languages 映射携带
// 每种语言的 tree-sitter S-expression 查询；引擎每次运行编译
// 它们一次，并为每个目标的语言运行相应的查询。PostFilter 是一个可选的第二遍过滤器，
// 接收原始 QueryResult 加上文件的源字节 — 用于
// 当探测器需要执行超出 tree-sitter
// 查询谓词支持的范围时（例如"此正则表达式匹配捕获 X 的文本"
// 与结构形状结合）。
type Detector struct {
	Name        string
	Description string
	Severity    string

	// Category lets the analyze layer fan rules out by purpose
	// ("sast", "hygiene", "performance", "correctness"). Empty
	// when the rule pre-dates the rule-library refactor — those
	// inherit Category="" and surface only through the legacy
	// unsafe_patterns bundle.
	Category string

	// CWE maps the rule to MITRE's Common Weakness Enumeration so
	// SARIF / DefectDojo / GitHub Code Scanning consumers can join
	// against canonical weakness IDs. Empty when the rule is pure
	// hygiene with no security implication.
	CWE string

	// OWASP maps the rule to the OWASP Top 10 category, e.g.
	// "A03:2021-Injection". Empty for non-web-app vulnerabilities.
	OWASP string

	// Tags are free-form taxonomy hooks: "injection", "deserialization",
	// "crypto", "xxe", "ssrf", "path-traversal", "secrets",
	// "deprecated", "django", "flask", etc. The analyze layer
	// supports tag-based filtering (`tags:"crypto,deserialization"`).
	Tags []string

	// References are URLs / CWE links / Bandit plugin IDs (e.g.
	// "B602", "bandit:subprocess_popen_with_shell_equals_true") so
	// an agent can cross-check the rule's intent without re-deriving
	// it from the description.
	References []string

	// Languages is keyed by the language string stored on KindFile
	// nodes ("go", "python", "typescript", …). Each value is a
	// tree-sitter S-expression. A capture named `match` is the
	// row's anchor; absent that, the engine falls back to the
	// longest captured node.
	Languages map[string]string

	// ExcludeTests defaults to true for detectors — a "panic in
	// library" rule firing inside `_test.go` is noise. Detectors
	// that intentionally inspect tests (e.g. a "test name doesn't
	// match prefix" rule) can flip this to false.
	ExcludeTests bool

	// PostFilter is optional. Return true to keep the match.
	PostFilter func(prequery.QueryResult, []byte) bool
}

var (
	detectorMu       sync.RWMutex
	detectorRegistry = map[string]*Detector{}
)

// RegisterDetector 将 d 添加到全局探测器注册表中。从
// detectors.go 中的包级别 init 为每个捆绑规则调用。
// 测试可以通过 RegisterDetector 注册额外的探测器 — 该
// API 有意导出，以便下游消费者（例如项目特定的 lint 集）
// 可以分层规则而无需 fork 引擎。
func RegisterDetector(d *Detector) {
	if d == nil || d.Name == "" {
		return
	}
	d.normalise()
	detectorMu.Lock()
	detectorRegistry[d.Name] = d
	detectorMu.Unlock()
}

func lookupDetector(name string) (*Detector, bool) {
	detectorMu.RLock()
	defer detectorMu.RUnlock()
	d, ok := detectorRegistry[name]
	return d, ok
}

// ListDetectors 返回所有已注册探测器的名称，
// 按字母顺序排序。由 MCP 层使用，在调用者传入未知探测器名称时
// 快速失败并给出有用的错误信息。
func ListDetectors() []string {
	detectorMu.RLock()
	defer detectorMu.RUnlock()
	names := make([]string, 0, len(detectorRegistry))
	for n := range detectorRegistry {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// DescribeDetectors 返回每个已注册探测器的丰富元数据，
// 适合在 MCP 工具描述中展示，以便
// 代理无需额外文档查找即可选择正确的规则。
func DescribeDetectors() []DetectorInfo {
	detectorMu.RLock()
	defer detectorMu.RUnlock()
	out := make([]DetectorInfo, 0, len(detectorRegistry))
	for _, d := range detectorRegistry {
		langs := make([]string, 0, len(d.Languages))
		for l := range d.Languages {
			langs = append(langs, l)
		}
		sort.Strings(langs)
		tags := append([]string(nil), d.Tags...)
		refs := append([]string(nil), d.References...)
		out = append(out, DetectorInfo{
			Name:        d.Name,
			Description: d.Description,
			Severity:    d.Severity,
			Category:    d.Category,
			CWE:         d.CWE,
			OWASP:       d.OWASP,
			Tags:        tags,
			References:  refs,
			Languages:   langs,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// DetectorsByCategory 返回 Category 匹配请求标签的所有已注册规则。
// 空的 `cats` 返回所有规则（包括遗留的未分类规则）。
// 由 analyze 层用于分发 `sast` / `hygiene` 等捆绑包。
func DetectorsByCategory(cats ...string) []*Detector {
	want := make(map[string]struct{}, len(cats))
	for _, c := range cats {
		c = strings.ToLower(strings.TrimSpace(c))
		if c == "" {
			continue
		}
		want[c] = struct{}{}
	}
	detectorMu.RLock()
	defer detectorMu.RUnlock()
	out := make([]*Detector, 0, len(detectorRegistry))
	for _, d := range detectorRegistry {
		if len(want) == 0 {
			out = append(out, d)
			continue
		}
		if _, ok := want[strings.ToLower(d.Category)]; ok {
			out = append(out, d)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// LookupDetector 返回给定名称的探测器。由 analyze 层在分发策展集时使用；
// 名称未知时返回 nil，以便调用者可以在跳过和报错之间决定。
func LookupDetector(name string) *Detector {
	d, _ := lookupDetector(name)
	return d
}

// DetectorInfo 是 MCP 层使用的只读投影。
type DetectorInfo struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Severity    string   `json:"severity"`
	Category    string   `json:"category,omitempty"`
	CWE         string   `json:"cwe,omitempty"`
	OWASP       string   `json:"owasp,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	References  []string `json:"references,omitempty"`
	Languages   []string `json:"languages"`
}

func (d *Detector) normalise() {
	d.Name = strings.TrimSpace(d.Name)
	if d.Severity == "" {
		d.Severity = "warning"
	}
	// Normalise language keys to the lowercase, hyphen-free form
	// the engine and the graph use.
	if len(d.Languages) > 0 {
		fixed := make(map[string]string, len(d.Languages))
		for k, v := range d.Languages {
			fixed[strings.ToLower(strings.TrimSpace(k))] = v
		}
		d.Languages = fixed
	}
	// (Tests-exclusion default lives in the engine — see
	// buildPlan; detectors don't need to flip a bit on every
	// entry.)
}
