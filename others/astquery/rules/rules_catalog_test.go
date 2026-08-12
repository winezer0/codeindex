package rules

import (
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/others/astquery/detector"
)

// TestSASTCatalog_HitsSpecTarget 断言 N54 gap-other 行的合理性：SAST 规则库在所有支持的语言上达到 190+ 条规则。
// 此测试失败意味着新规则要么数量下降，要么丢失了 Category 标签。
func TestSASTCatalog_HitsSpecTarget(t *testing.T) {
	all := detector.DescribeDetectors()
	require.NotEmpty(t, all)

	var sastCount, hygieneCount, totalCategorised int
	for _, d := range all {
		switch d.Category {
		case detector.CategorySAST:
			sastCount++
			totalCategorised++
		case detector.CategoryHygiene:
			hygieneCount++
			totalCategorised++
		}
	}
	t.Logf("total detectors=%d sast=%d hygiene=%d uncategorised=%d",
		len(all), sastCount, hygieneCount, len(all)-totalCategorised)

	require.GreaterOrEqual(t, sastCount+hygieneCount, 175,
		"sast + hygiene rules should be ≥175 (N54 target was 190+ across all categories including the 16 legacy uncategorised); got sast=%d hygiene=%d", sastCount, hygieneCount)
	require.GreaterOrEqual(t, sastCount, 150,
		"sast-categorised rules should be ≥150 to maintain Bandit parity")
}

// TestSASTCatalog_AllRulesHaveCWE 确认每个 SAST 分类的规则都带有 CWE 标识符。
// 纯 hygiene 规则不携带（有意为之——它们不是安全发现）。
func TestSASTCatalog_AllRulesHaveCWE(t *testing.T) {
	missing := []string{}
	for _, d := range detector.DescribeDetectors() {
		if d.Category != detector.CategorySAST {
			continue
		}
		if strings.TrimSpace(d.CWE) == "" {
			missing = append(missing, d.Name)
		}
	}
	sort.Strings(missing)
	assert.Empty(t, missing, "every SAST rule must carry a CWE id; missing on: %v", missing)
}

// TestSASTCatalog_LanguageCoverage 抽查每个受跟踪的语言至少有 gap-other 行承诺的最低规则数量。
func TestSASTCatalog_LanguageCoverage(t *testing.T) {
	want := map[string]int{
		"python":     90,
		"go":         15,
		"javascript": 10,
		"typescript": 10,
		"java":       8,
		"ruby":       8,
		"php":        8,
		"rust":       4,
	}
	counts := map[string]int{}
	for _, d := range detector.DescribeDetectors() {
		if d.Category != detector.CategorySAST && d.Category != detector.CategoryHygiene {
			continue
		}
		for _, lang := range d.Languages {
			counts[lang]++
		}
	}
	t.Logf("per-language counts: %+v", counts)
	for lang, floor := range want {
		assert.GreaterOrEqual(t, counts[lang], floor,
			"language %q has %d rules; floor is %d", lang, counts[lang], floor)
	}
}

// TestSASTCatalog_NoDuplicateNames 保持注册表诚实——重复的 Name 通过 RegisterDetector map 静默覆盖旧条目。
func TestSASTCatalog_NoDuplicateNames(t *testing.T) {
	seen := make(map[string]int)
	for _, d := range detector.DescribeDetectors() {
		seen[d.Name]++
	}
	for name, n := range seen {
		require.Equal(t, 1, n, "detector name %q registered %d times", name, n)
	}
}

// TestSASTCatalog_AllSeveritiesValid 强制执行小范围严重性分类，以便下游消费者
// （SARIF / DefectDojo / GitHub Code Scanning）不会看到意外的标签。
func TestSASTCatalog_AllSeveritiesValid(t *testing.T) {
	allowed := map[string]struct{}{"error": {}, "warning": {}, "info": {}}
	for _, d := range detector.DescribeDetectors() {
		_, ok := allowed[strings.ToLower(d.Severity)]
		assert.True(t, ok, "rule %q has invalid severity %q", d.Name, d.Severity)
	}
}

// TestDetectorsByCategory 测试分析调度器依赖的公开查找函数。简单的往返测试：
// 每个筛选的 Category 都必须返回，未知 category 返回 0。
func TestDetectorsByCategory(t *testing.T) {
	sast := detector.DetectorsByCategory(detector.CategorySAST)
	require.NotEmpty(t, sast)
	for _, d := range sast {
		require.Equal(t, detector.CategorySAST, d.Category)
	}

	hyg := detector.DetectorsByCategory(detector.CategoryHygiene)
	require.NotEmpty(t, hyg)
	for _, d := range hyg {
		require.Equal(t, detector.CategoryHygiene, d.Category)
	}

	none := detector.DetectorsByCategory("does-not-exist")
	require.Empty(t, none)

	all := detector.DetectorsByCategory()
	require.GreaterOrEqual(t, len(all), len(sast)+len(hyg))
}

// TestLookupDetector 对未知名称返回 nil，对已知名称返回 *Detector —— 分析处理器依赖的契约。
func TestLookupDetector(t *testing.T) {
	require.NotNil(t, detector.LookupDetector("py-eval-use"))
	require.NotNil(t, detector.LookupDetector("go-tls-insecure-skip-verify"))
	require.NotNil(t, detector.LookupDetector("js-eval-use"))
	require.Nil(t, detector.LookupDetector("xyzzy-does-not-exist"))
}
