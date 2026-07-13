package astquery

import (
	"fmt"
	"os"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// userRuleFile 是可插拔领域提取器规则文件的 TOML 模式：
//
//	[[rule]]
//	name        = "feature-flag-register"
//	description = "calls to flags.Register"
//	domain      = "feature_flag"
//	severity    = "info"
//	tags        = ["flags"]
//	[rule.query]
//	go = '(call_expression function: (selector_expression ...)) @match'
type userRuleFile struct {
	Rule []userRule `toml:"rule"`
}

// userRule 是一个 TOML 定义的领域提取器规则。每个都成为在 Category "domain" 下注册的
// astquery Detector，因此整个规则执行和 `analyze kind=domain` 表面被重用。
type userRule struct {
	Name        string `toml:"name"`
	Description string `toml:"description"`
	// Domain labels the rule's purpose — http_route / cli_command /
	// feature_flag / i18n / event_bus / custom. It becomes a tag so
	// `analyze kind=domain tag:<domain>` filters to it.
	Domain   string   `toml:"domain"`
	Severity string   `toml:"severity"`
	Tags     []string `toml:"tags"`
	// Query maps a language ("go", "python", …) to a tree-sitter
	// S-expression. A capture named `match` anchors the row.
	Query map[string]string `toml:"query"`
}

// LoadUserRulesData 解析 TOML 领域提取器规则定义，
// 并将每个注册为 Category "domain" 下的 astquery Detector。
// 返回注册的规则数量。解析错误或无效规则中止加载 —
// 来自同一文件的已注册规则保持注册状态。
func LoadUserRulesData(data []byte) (int, error) {
	var f userRuleFile
	if err := toml.Unmarshal(data, &f); err != nil {
		return 0, fmt.Errorf("astquery: parse user rules: %w", err)
	}
	n := 0
	for _, r := range f.Rule {
		d, err := r.toDetector()
		if err != nil {
			return n, err
		}
		RegisterDetector(d)
		n++
	}
	return n, nil
}

// LoadUserRulesFile 读取 TOML 规则文件并注册其规则。
func LoadUserRulesFile(path string) (int, error) {
	data, err := os.ReadFile(path) //nolint:gosec // path is operator-supplied config
	if err != nil {
		return 0, fmt.Errorf("astquery: read user rules %s: %w", path, err)
	}
	return LoadUserRulesData(data)
}

// toDetector converts a TOML rule into a registrable Detector. The
// detector name is prefixed `user:` so a user rule can never clobber a
// bundled SAST / hygiene rule.
func (r userRule) toDetector() (*Detector, error) {
	name := strings.TrimSpace(r.Name)
	if name == "" {
		return nil, fmt.Errorf("astquery: user rule missing name")
	}
	langs := map[string]string{}
	for lang, q := range r.Query {
		lang = strings.ToLower(strings.TrimSpace(lang))
		q = strings.TrimSpace(q)
		if lang != "" && q != "" {
			langs[lang] = q
		}
	}
	if len(langs) == 0 {
		return nil, fmt.Errorf("astquery: user rule %q has no query patterns", name)
	}
	domain := strings.TrimSpace(r.Domain)
	if domain == "" {
		domain = "custom"
	}
	severity := strings.TrimSpace(r.Severity)
	if severity == "" {
		severity = "info"
	}
	desc := strings.TrimSpace(r.Description)
	if desc == "" {
		desc = "user-defined " + domain + " rule"
	}
	tags := append([]string{"user-rule", domain}, r.Tags...)
	return &Detector{
		Name:         "user:" + name,
		Description:  desc,
		Severity:     severity,
		Category:     "domain",
		Tags:         tags,
		Languages:    langs,
		ExcludeTests: false,
	}, nil
}
