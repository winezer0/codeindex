package dangerous

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/winezer0/codeindex/audit"
)

// TestCategories_FixedOrder 验证类别枚举数量与顺序固定。
func TestCategories_FixedOrder(t *testing.T) {
	cats := Categories()
	assert.Len(t, cats, 14, "应有 14 个危险函数类别")
	assert.Equal(t, CategoryCommandInjection, cats[0])
	assert.Equal(t, CategoryRedirect, cats[len(cats)-1])
}

// TestGoRegistered 验证 Go 语言清单已注册且字段回填 Language。
func TestGoRegistered(t *testing.T) {
	all := ListAll("go")
	assert.NotEmpty(t, all, "Go 危险函数清单不应为空")
	for _, f := range all {
		assert.Equal(t, "go", f.Language, "register 应回填 Language 字段")
		assert.NotEmpty(t, f.QualName)
		assert.NotEmpty(t, f.Name)
		assert.NotEmpty(t, f.Category)
		assert.NotEmpty(t, f.Package)
	}
}

// TestList_FilterByCategory 验证按类别过滤。
func TestList_FilterByCategory(t *testing.T) {
	cmds := List("go", CategoryCommandInjection)
	assert.NotEmpty(t, cmds)
	for _, f := range cmds {
		assert.Equal(t, CategoryCommandInjection, f.Category)
	}
	sqls := List("go", CategorySQLInjection)
	assert.NotEmpty(t, sqls)
	for _, f := range sqls {
		assert.Equal(t, CategorySQLInjection, f.Category)
	}
}

// TestList_EmptyCategoryReturnsAll 验证 category 为空返回全部。
func TestList_EmptyCategoryReturnsAll(t *testing.T) {
	all := List("go", "")
	assert.Equal(t, ListAll("go"), all)
}

// TestList_UnknownLanguage 验证未注册语言返回空切片（非 nil 安全）。
func TestList_UnknownLanguage(t *testing.T) {
	got := List("rust", "")
	assert.NotNil(t, got)
	assert.Empty(t, got)
}

// TestLanguages_Sorted 验证语言列表字典序且含 go。
func TestLanguages_Sorted(t *testing.T) {
	langs := Languages()
	assert.Contains(t, langs, "go")
	for i := 1; i < len(langs); i++ {
		assert.True(t, langs[i-1] <= langs[i], "语言列表应字典序")
	}
}

// TestToCallFlowRules_Backward 验证转为反向方法流规则（查谁调用了危险函数）。
func TestToCallFlowRules_Backward(t *testing.T) {
	funcs := List("go", CategoryCommandInjection)
	rules := ToCallFlowRules(funcs, "backward", 8)
	assert.Len(t, rules, len(funcs))
	for i, r := range rules {
		assert.Equal(t, funcs[i].QualName, r.Seed)
		assert.Equal(t, funcs[i].Package, r.SeedPackage, "SeedPackage 应为完整导入路径")
		assert.Equal(t, funcs[i].Name, r.SeedSymbol, "SeedSymbol 应为符号短名")
		assert.Equal(t, "backward", r.Direction)
		assert.Equal(t, 8, r.MaxDepth)
		assert.Contains(t, r.Name, "command-injection")
	}
}

// TestToCallFlowRules_Empty 验证空输入返回非 nil 空切片。
func TestToCallFlowRules_Empty(t *testing.T) {
	rules := ToCallFlowRules(nil, "forward", 4)
	assert.NotNil(t, rules)
	assert.Empty(t, rules)
}

// TestToCallFlowRules_ProducesAuditType 验证返回类型是 audit.CallFlowRule，
// 确认子包仅依赖父包 audit（不依赖 graph_store/query）。
func TestToCallFlowRules_ProducesAuditType(t *testing.T) {
	funcs := List("go", CategoryPathTraversal)
	rules := ToCallFlowRules(funcs, "forward", 6)
	assert.NotEmpty(t, rules)
	var _ []audit.CallFlowRule = rules
}
