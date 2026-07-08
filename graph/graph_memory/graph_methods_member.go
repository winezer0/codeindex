package graph_memory

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/parser/basetypes"
)

// MemberMethodsByType 按类型批量查询所属成员方法（内存参考实现）
// 遍历成员归属类边 EdgeMemberOf，关联节点表过滤出方法类型节点，
// 提取解析器所需的四项字段；内存逻辑与解析器原有遍历逻辑完全一致，
// 封装为独立接口后，磁盘后端可将关联查询合并为单次查询优化IO
//
// 空图无数据时返回 nil；按方法ID自动去重，
// 即使同一条成员归属边重复写入，每个方法在结果中也仅保留一条记录
func (g *Graph) MemberMethodsByType() map[string][]graph_store.MemberMethodInfo {
	out := map[string][]graph_store.MemberMethodInfo{}
	seen := map[string]map[string]struct{}{}
	for e := range g.EdgesByKind(basetypes.EdgeMemberOf) {
		if e == nil {
			continue
		}
		m := g.GetNode(e.From)
		if m == nil || m.Kind != basetypes.KindMethod {
			continue
		}
		typeID := e.To
		dedup := seen[typeID]
		if dedup == nil {
			dedup = make(map[string]struct{})
			seen[typeID] = dedup
		}
		if _, ok := dedup[m.ID]; ok {
			continue
		}
		dedup[m.ID] = struct{}{}
		out[typeID] = append(out[typeID], graph_store.MemberMethodInfo{
			MethodID:   m.ID,
			Name:       m.Name,
			FilePath:   m.FilePath,
			StartLine:  m.StartLine,
			RepoPrefix: m.RepoPrefix,
		})
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
