package plugins

import (
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver2/core"
	"github.com/winezer0/codeindex/resolver2/synth"
	"github.com/winezer0/parser/basetypes"
)

// myBatisStubPrefix is the placeholder namespace the MyBatis mapper-XML
// extractor emits for the call edge that runs from a SQL statement node
// back to the Java DAO method that executes it
// (`UNRS::mybatis::<namespace>::<id>`).
const myBatisStubPrefix = unresolvedPrefix + "mybatis::"

// NewMyBatisResolver 创建 MyBatis mapper-call 解析器。
// 返回一个 core.Resolver，在执行时把 mapper-XML 抽取器为每条 SQL 语句
// 发出的占位调用边（指向 `UNRS::mybatis::<namespace>::<id>`）落定到
// 该语句所实现的 Java DAO/Mapper 接口方法上。
//
// `<mapper namespace>` 即 Java 接口 FQCN（`com.app.UserMapper`）；语句 `id`
// 即方法名（`findUser`）。Java 抽取器把接口方法发出为
// `<filePath>::<SimpleClassName>.<method>` 形状的节点，并打上
// `Meta[basetypes.MetaReceiver]=<SimpleClassName>`。因此该连接用 `<SimpleClassName>.<id>`
// （Java 节点 ID 末尾的 `::Class.method` 组成部分）对每个 Java 方法节点做后缀
// 匹配，优先同仓库候选，回退到工作区范围内唯一的匹配。
func NewMyBatisResolver() core.Resolver {
	return core.NewNamedResolver(synth.SynthMyBatis, core.ResolverFunc(resolveMyBatisCalls))
}

// resolveMyBatisCalls 是 MyBatis mapper 层的图级物化 pass。mapper-XML 抽取器
// 为每条 `<select>/<insert>/<update>/<delete>` 语句发出一个节点（ID
// `<namespace>::<id>`），外加一条从该语句节点到
// `UNRS::mybatis::<namespace>::<id>` 占位符的 EdgeCalls 边，携带
// `Meta[basetypes.MetaVia]="mybatis.mapper"` 以及 `mybatis_namespace` /
// `mybatis_statement`。本 pass 把每条这样的边连接到该语句所实现的 Java DAO /
// Mapper 接口方法上。
//
// `<mapper namespace>` 即 Java 接口 FQCN（`com.app.UserMapper`）；语句 `id`
// 即方法名（`findUser`）。Java 抽取器把接口方法发出为
// `<filePath>::<SimpleClassName>.<method>` 形状的节点，并打上
// `Meta[basetypes.MetaReceiver]=<SimpleClassName>`。因此该连接用 `<SimpleClassName>.<id>`
// （Java 节点 ID 末尾的 `::Class.method` 组成部分）对每个 Java 方法节点做后缀
// 匹配，优先同仓库候选，回退到工作区范围内唯一的匹配。
//
// 本 pass 为全量重算且幂等：每条 mybatis.mapper 边的目标在每次调用时都从其自身
// 的 `mybatis_namespace` / `mybatis_statement` meta 重新计算，故对 mapper XML 或
// Java 接口任一文件重建索引后 meta 保持不变，下一 pass 会重新落地（或取消落地）
// 该边。graph.ReindexEdges 保持 out/in 桶一致。其方法已不在图中的边会被重置回
// 占位符，并丢失其解析等级 metadata。
//
// 解析后的边被打上溯源 Meta
// （`synthesized_by="mybatis"`、`provenance="heuristic"`），以便下游消费者能区分
// 框架合成的绑定与直接抽取的调用。
//
// 返回 pass 之后指向已解析 Java 方法的 mybatis.mapper 边数量。
func resolveMyBatisCalls(g graph_store.Store) int {
	if g == nil {
		return 0
	}

	idx := buildMyBatisMethodIndex(g)
	resolved := 0
	var reindexBatch []graph_store.EdgeReindex

	// First sweep: collect every mybatis.mapper edge plus the From IDs we
	// need to read PkgName off, so the per-edge GetNode below collapses
	// to a single GetNodesByIDs batch on disk backends.
	type stubEdge struct {
		edge                 *basetypes.Edge
		namespace, statement string
	}
	var stubs []stubEdge
	fromIDs := map[string]struct{}{}
	for e := range g.EdgesByKind(basetypes.EdgeCalls) {
		if e == nil || e.Meta == nil {
			continue
		}
		if v, _ := e.Meta[basetypes.MetaVia].(string); v != "mybatis.mapper" {
			continue
		}
		ns, _ := e.Meta["mybatis_namespace"].(string)
		stmt, _ := e.Meta["mybatis_statement"].(string)
		if ns == "" || stmt == "" {
			continue
		}
		stubs = append(stubs, stubEdge{edge: e, namespace: ns, statement: stmt})
		if e.From != "" {
			fromIDs[e.From] = struct{}{}
		}
	}
	fromList := make([]string, 0, len(fromIDs))
	for id := range fromIDs {
		fromList = append(fromList, id)
	}
	fromNodes := g.GetNodesByIDs(fromList)

	for _, s := range stubs {
		e := s.edge
		callerRepo := ""
		if from := fromNodes[e.From]; from != nil {
			callerRepo = from.PkgName
		}
		methodID, origin, conf := idx.lookup(s.namespace, s.statement, callerRepo)

		want := methodID
		if want == "" {
			want = myBatisStubPlaceholder(s.namespace, s.statement)
		}
		if e.To == want {
			if methodID != "" {
				resolved++
			}
			continue
		}

		oldTo := e.To
		e.To = want
		if e.Meta == nil {
			e.Meta = map[string]any{}
		}
		if methodID != "" {
			e.Origin = origin
			e.Confidence = conf
			e.ConfidenceLabel = "EXTRACTED"
			e.Meta["mybatis_resolution"] = origin
			synth.Stamp(e, synth.SynthMyBatis)
			resolved++
		} else {
			// Re-orphaned (method removed since the last pass): drop the
			// resolution-tier metadata so the edge reads as a plain
			// unresolved placeholder again.
			e.Origin = ""
			e.Confidence = 0
			e.ConfidenceLabel = ""
			delete(e.Meta, "mybatis_resolution")
			synth.Unstamp(e)
		}
		reindexBatch = append(reindexBatch, graph_store.EdgeReindex{Edge: e, OldTo: oldTo})
	}
	if len(reindexBatch) > 0 {
		g.ReindexEdges(reindexBatch)
	}
	return resolved
}

// myBatisStubPlaceholder is the canonical placeholder target for an
// unresolved MyBatis mapper-statement call.
func myBatisStubPlaceholder(namespace, statement string) string {
	return myBatisStubPrefix + namespace + "::" + statement
}

// myBatisMethodIndex maps a "<SimpleClassName>.<method>" key to the Java
// method nodes that match it.
type myBatisMethodIndex struct {
	byKey map[string][]*basetypes.Node
}

// lookup returns the Java DAO method node for (namespace, statement),
// preferring a same-repo candidate over a cross-repo one. namespace is
// the interface FQCN (`com.app.UserMapper`); its simple class name plus
// the statement id form the join key. Returns ("", "", 0) when no unique
// method is found.
func (idx *myBatisMethodIndex) lookup(namespace, statement, callerRepo string) (id, origin string, confidence float64) {
	key := myBatisJoinKey(namespace, statement)
	if key == "" {
		return "", "", 0
	}
	cands := idx.byKey[key]
	if len(cands) == 0 {
		return "", "", 0
	}
	var sameRepo []*basetypes.Node
	for _, n := range cands {
		if callerRepo != "" && n.PkgName == callerRepo {
			sameRepo = append(sameRepo, n)
		}
	}
	if len(sameRepo) == 1 {
		return sameRepo[0].ID, basetypes.OriginASTInferred, 0.7
	}
	if len(sameRepo) == 0 && len(cands) == 1 {
		return cands[0].ID, basetypes.OriginASTInferred, 0.7
	}
	return "", "", 0
}

// buildMyBatisMethodIndex walks every Java method node once and indexes
// it by its "<SimpleClassName>.<method>" key, derived from the trailing
// `::Class.method` component of the node ID (with the node's `receiver`
// Meta as a cross-check). One pass replaces an AllNodes scan per edge.
func buildMyBatisMethodIndex(g graph_store.Store) *myBatisMethodIndex {
	idx := &myBatisMethodIndex{byKey: map[string][]*basetypes.Node{}}
	for n := range g.NodesByKind(basetypes.KindMethod) {
		if n == nil || n.Language != "java" {
			continue
		}
		key := javaMethodJoinKey(n)
		if key == "" {
			continue
		}
		idx.byKey[key] = append(idx.byKey[key], n)
	}
	return idx
}

// myBatisJoinKey builds the "<SimpleClassName>.<statement>" join key from
// a mapper namespace (interface FQCN) and a statement id. The simple
// class name is the last dotted component of the FQCN
// (`com.app.UserMapper` → `UserMapper`).
func myBatisJoinKey(namespace, statement string) string {
	if namespace == "" || statement == "" {
		return ""
	}
	simple := namespace
	if i := strings.LastIndex(simple, "."); i >= 0 {
		simple = simple[i+1:]
	}
	if simple == "" {
		return ""
	}
	return simple + "." + statement
}

// javaMethodJoinKey returns the "<SimpleClassName>.<method>" key for a
// Java method node. The Java extractor emits method node IDs shaped
// `<filePath>::<ClassName>.<method>` and stamps `Meta[basetypes.MetaReceiver]` with
// the class name; the trailing `::`-delimited component of the ID is the
// canonical source, with the receiver Meta as a fallback when the ID
// carries a disambiguating suffix (e.g. `_L42`).
func javaMethodJoinKey(n *basetypes.Node) string {
	if n == nil {
		return ""
	}
	tail := n.ID
	if i := strings.LastIndex(tail, "::"); i >= 0 {
		tail = tail[i+2:]
	}
	// The tail is normally "Class.method"; honour a one-off
	// line-disambiguated suffix the extractor appends on collisions
	// ("Class.method_L42") by reconstructing from receiver + Name.
	if recv, _ := n.Meta[basetypes.MetaReceiver].(string); recv != "" && n.Name != "" {
		simple := recv
		if i := strings.LastIndex(simple, "."); i >= 0 {
			simple = simple[i+1:]
		}
		return simple + "." + n.Name
	}
	if tail == "" || !strings.Contains(tail, ".") {
		return ""
	}
	return tail
}
