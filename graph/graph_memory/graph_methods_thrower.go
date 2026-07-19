package graph_memory

import (
	"slices"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// ThrowerErrorSurface 异常抛出点表面分析（内存参考实现），对应存储层 ThrowerErrorSurfacer 接口
// 1. 遍历所有异常抛出类型边，按抛出方做目标节点去重统计；
// 2. 再遍历每个抛出节点的出边，提取关联错误提示字符串；
// 磁盘后端可将两轮遍历合并为服务端分组聚合查询，优化查询性能
func (g *Graph) ThrowerErrorSurface(pathPrefix string) []graph_store.ThrowerErrorRow {
	byThrower := map[string]*graph_store.ThrowerErrorRow{}
	addUnique := func(set []string, v string) []string {
		if slices.Contains(set, v) {
			return set
		}
		return append(set, v)
	}
	for e := range g.EdgesByKind(basetypes.EdgeThrows) {
		if e == nil {
			continue
		}
		if pathPrefix != "" && !strings.HasPrefix(e.SourceFile, pathPrefix) {
			continue
		}
		row, ok := byThrower[e.From]
		if !ok {
			file := e.SourceFile
			line := e.Line
			n := g.GetNode(e.From)
			if n != nil {
				if file == "" {
					file = n.FilePath
				}
				if line == 0 {
					line = n.StartLine
				}
			}
			row = &graph_store.ThrowerErrorRow{ThrowerID: e.From, FilePath: file, Line: line}
			byThrower[e.From] = row
		}
		row.Throws++
		row.ErrorTargets = addUnique(row.ErrorTargets, e.To)
	}
	for thrower, row := range byThrower {
		for _, e := range g.GetOutEdges(thrower) {
			if e == nil || e.Kind != basetypes.EdgeEmits {
				continue
			}
			n := g.GetNode(e.To)
			if n == nil || n.Kind != basetypes.KindString {
				continue
			}
			ctxLabel, _ := n.Meta[basetypes.MetaContext].(string)
			if ctxLabel != "error_msg" {
				continue
			}
			row.ErrorMsgs = addUnique(row.ErrorMsgs, n.Name)
		}
	}
	out := make([]graph_store.ThrowerErrorRow, 0, len(byThrower))
	for _, r := range byThrower {
		out = append(out, *r)
	}
	return out
}
