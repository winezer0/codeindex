package testdata_indexer_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

var weakOriginBudgets = map[string]map[string]int{
	basetypes.OriginTextMatched: {
		"cpp":        0,
		"go":         0,
		"java":       0,
		"js":         0,
		"rust":       0,
		"typescript": 0,
	},
	basetypes.OriginSpeculative: {
		"go": 0,
	},
}

// requireResolvedQualityBudget 验证 resolved 边不含未解析端点且弱来源数量不超过预算。
func requireResolvedQualityBudget(t *testing.T, lang string, edges []*basetypes.Edge) {
	t.Helper()
	counts := map[string]int{}
	var samples []string
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		requireNoUnresolvedEndpoint(t, lang, edge)
		requireNoContainsExternalModule(t, lang, edge)
		requireSpeculativeMetadata(t, lang, edge)
		if !isWeakOrigin(edge.Origin) {
			continue
		}
		counts[edge.Origin]++
		if len(samples) < 8 {
			samples = append(samples, weakOriginSample(edge))
		}
	}
	for origin, byLang := range weakOriginBudgets {
		require.LessOrEqual(t, counts[origin], byLang[lang], "unexpected weak origin budget for %s/%s: %v", lang, origin, samples)
	}
}

// requireNoUnresolvedEndpoint 验证边的两端都没有旧式未解析占位符。
func requireNoUnresolvedEndpoint(t *testing.T, lang string, edge *basetypes.Edge) {
	t.Helper()
	require.NotContains(t, edge.From, "UNRS::", "resolved edge from must not contain UNRS for %s: %s", lang, weakOriginSample(edge))
	require.NotContains(t, edge.To, "UNRS::", "resolved edge to must not contain UNRS for %s: %s", lang, weakOriginSample(edge))
	require.False(t, basetypes.IsUnresolvedTarget(edge.From), "resolved edge from must be concrete for %s: %s", lang, weakOriginSample(edge))
	require.False(t, basetypes.IsUnresolvedTarget(edge.To), "resolved edge to must be concrete for %s: %s", lang, weakOriginSample(edge))
}

// requireNoContainsExternalModule 验证 contains 不直接指向外部模块。
func requireNoContainsExternalModule(t *testing.T, lang string, edge *basetypes.Edge) {
	t.Helper()
	if edge.Kind != basetypes.EdgeContains {
		return
	}
	target := basetypes.ParseUnifiedNodeID(edge.To)
	if target.NodeKind != basetypes.KindModule || !basetypes.IsExternalSource(target.Ecosys) {
		return
	}
	require.Failf(t, "contains edge must not target external module", "%s: %s", lang, weakOriginSample(edge))
}

// requireSpeculativeMetadata 验证 speculative 边携带可解释元数据。
func requireSpeculativeMetadata(t *testing.T, lang string, edge *basetypes.Edge) {
	t.Helper()
	if edge.Origin != basetypes.OriginSpeculative {
		return
	}
	require.NotNil(t, edge.Meta, "speculative edge must carry meta for %s: %s", lang, weakOriginSample(edge))
	require.Equal(t, true, edge.Meta[basetypes.MetaSpeculative], "speculative edge must set MetaSpeculative for %s: %s", lang, weakOriginSample(edge))
	require.NotEmpty(t, edge.Meta[basetypes.MetaResolverReason], "speculative edge must explain resolver_reason for %s: %s", lang, weakOriginSample(edge))
}

// isWeakOrigin 判断边来源是否属于质量风险预算。
func isWeakOrigin(origin string) bool {
	_, ok := weakOriginBudgets[origin]
	return ok
}

// weakOriginSample 生成弱来源边的紧凑失败样例。
func weakOriginSample(edge *basetypes.Edge) string {
	if edge == nil {
		return ""
	}
	from := compactNodeID(edge.From)
	to := compactNodeID(edge.To)
	return fmt.Sprintf("%s:%d %s %s -> %s origin=%s", edge.SourceFile, edge.Line, edge.Kind, from, to, edge.Origin)
}

// compactNodeID 压缩节点 ID 以便测试失败信息可读。
func compactNodeID(id string) string {
	if len(id) <= 80 {
		return id
	}
	return strings.TrimSpace(id[:77]) + "..."
}
