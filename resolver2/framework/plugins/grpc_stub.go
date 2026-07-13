// Package plugins 提供 resolver2 的框架合成器插件实现。
// 每个插件将框架特定的调用模式——gRPC stub→handler、Temporal workflow→activity 等——
// 物化为真正落定的图边。
package plugins

import (
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver2/core"
	"github.com/winezer0/codeindex/resolver2/synth"
	"github.com/winezer0/parser/basetypes"
)

// grpcStubPrefix 是 Go 抽取器为本地不可落定的 gRPC 客户端 stub 调用
// 发出的占位命名空间（`UNRS::grpc::<Service>::<Method>`）。
const grpcStubPrefix = unresolvedPrefix + "grpc::"

// NewGRPCStubResolver 创建 gRPC stub-call 解析器。
// 返回一个 core.Resolver，在执行时将每条 gRPC 客户端 stub 方法调用
// ——由 Go 抽取器以 EdgeCalls 边发出，指向 `UNRS::grpc::<Service>::<Method>` 占位符——
// 落定到实现该 RPC 的服务端 handler 方法上。
//
// Handler 发现按优先级使用两个信号：
//
//  1. 注册。生成的 gRPC 代码中的 `Register<Service>Server` 辅助函数由服务端
//     调用，第二个参数为具体实现
//     （`pb.RegisterUserServiceServer(s, &userServer{})`）。Go 抽取器在该调用边上
//     打上 `grpc_register_service` / `grpc_register_impl` meta；本 pass 按名称
//     连接到 impl 类型的方法。最精确——不依赖 InferImplements，也不依赖前向兼容
//     的 `Unimplemented<Service>Server` 嵌入模式。解析后的边运行在 ast_resolved
//     等级。
//
//  2. 接口满足。当未找到注册时，本 pass 回退到 `<Service>Server` 接口以及
//     EdgeImplements 它的具体类型（跳过生成的 `Unimplemented*` stub 类型）。
//     解析后的边运行在 ast_inferred 等级。
func NewGRPCStubResolver() core.Resolver {
	return core.NewNamedResolver(synth.SynthGRPCStub, resolveGRPCStubCalls)
}

// resolveGRPCStubCalls 是 gRPC stub-call 层（M4）的图级物化 pass。
// 该 pass 为全量重算且幂等：每条 grpc.stub 边的目标都从其自身的
// `grpc_service` / `grpc_method` meta 重新计算，故对增量安全——客户端或服务端
// 任一文件重建索引后 meta 保持不变，下一 pass 会重新落地（或取消落地）该边。
// graph.ReindexEdge 保持 out/in 桶一致。其 handler 已不在图中的边会被重置回
// 占位符，并丢失其解析等级 metadata。
//
// 返回 pass 之后指向已解析 handler 的 grpc.stub 边数量。
func resolveGRPCStubCalls(g graph_store.Store) int {
	if g == nil {
		return 0
	}

	idx := buildGRPCHandlerIndex(g)
	resolved := 0
	var reindexBatch []graph_store.EdgeReindex
	// First pass: collect every grpc.stub edge plus the From IDs we'll
	// need to read PkgName off, so the per-edge GetNode below
	// collapses to a single GetNodesByIDs batch on disk backends.
	type stubEdge struct {
		edge            *basetypes.Edge
		service, method string
	}
	var stubs []stubEdge
	fromIDs := make(map[string]struct{})
	for e := range g.EdgesByKind(basetypes.EdgeCalls) {
		if e == nil || e.Meta == nil {
			continue
		}
		if v, _ := e.Meta[basetypes.MetaVia].(string); v != basetypes.ViaGRPCStub {
			continue
		}
		service, _ := e.Meta["grpc_service"].(string)
		method, _ := e.Meta["grpc_method"].(string)
		if service == "" || method == "" {
			continue
		}
		stubs = append(stubs, stubEdge{edge: e, service: service, method: method})
		if e.From != "" {
			fromIDs[e.From] = struct{}{}
		}
	}
	fromList := make([]string, 0, len(fromIDs))
	for id := range fromIDs {
		fromList = append(fromList, id)
	}
	callerNodes := g.GetNodesByIDs(fromList)

	for _, s := range stubs {
		e := s.edge
		callerRepo := ""
		if from := callerNodes[e.From]; from != nil {
			callerRepo = from.PkgName
		}
		handlerID, origin, conf := idx.lookup(s.service, s.method, callerRepo)

		want := handlerID
		if want == "" {
			want = grpcStubPlaceholder(s.service, s.method)
		}
		if e.To == want {
			if handlerID != "" {
				resolved++
			}
			continue
		}

		oldTo := e.To
		e.To = want
		if handlerID != "" {
			e.Origin = origin
			e.Confidence = conf
			e.ConfidenceLabel = "EXTRACTED"
			e.Meta["grpc_resolution"] = origin
			synth.Stamp(e, synth.SynthGRPCStub)
			resolved++
		} else {
			// Re-orphaned (handler removed since the last pass): drop the
			// resolution-tier metadata so the edge reads as a plain
			// unresolved placeholder again.
			e.Origin = ""
			e.Confidence = 0
			e.ConfidenceLabel = ""
			delete(e.Meta, "grpc_resolution")
			synth.Unstamp(e)
		}
		reindexBatch = append(reindexBatch, graph_store.EdgeReindex{Edge: e, OldTo: oldTo})
	}
	if len(reindexBatch) > 0 {
		g.ReindexEdges(reindexBatch)
	}
	return resolved
}

// grpcStubPlaceholder 是未解析 gRPC stub 调用的规范占位符目标。
func grpcStubPlaceholder(service, method string) string {
	return grpcStubPrefix + service + "::" + method
}

// grpcHandlerIndex 将 gRPC 服务名称映射到候选 handler 方法节点，
// 通过注册信号和接口信号发现。
type grpcHandlerIndex struct {
	registration map[string][]*basetypes.Node // service → impl method nodes (ast_resolved)
	iface        map[string][]*basetypes.Node // service → impl method nodes (ast_inferred)
}

// lookup 对 (service, method) 返回 handler 节点 ID，优先用注册信号而非接口信号，
// 优先同仓库候选而非跨仓库候选。未找到唯一 handler 时返回 ("", "", 0)。
func (idx *grpcHandlerIndex) lookup(service, method, callerRepo string) (id, origin string, confidence float64) {
	if n := pickGRPCHandler(idx.registration[service], method, callerRepo); n != nil {
		return n.ID, basetypes.OriginASTResolved, 0.9
	}
	if n := pickGRPCHandler(idx.iface[service], method, callerRepo); n != nil {
		return n.ID, basetypes.OriginASTInferred, 0.7
	}
	return "", "", 0
}

// buildGRPCHandlerIndex 遍历图一次，通过两种发现信号按 service 索引服务端 gRPC handler 方法。
func buildGRPCHandlerIndex(g graph_store.Store) *grpcHandlerIndex {
	typesByName := map[string][]*basetypes.Node{}
	ifacesByName := map[string][]*basetypes.Node{}
	typeAndIfaceNodes := nodesByKindsOrAll(g, basetypes.KindType, basetypes.KindInterface)
	for _, n := range typeAndIfaceNodes {
		switch n.Kind {
		case basetypes.KindType:
			typesByName[n.Name] = append(typesByName[n.Name], n)
		case basetypes.KindInterface:
			ifacesByName[n.Name] = append(ifacesByName[n.Name], n)
		}
	}

	// methodsByType: type node ID → its method nodes (via EdgeMemberOf).
	// Use the MemberMethodsByType capability — projects only the four
	// columns we read (id/name/file/line) per row, no per-edge GetNode.
	rawMembers := memberMethodInfosByType(g)
	methodsByType := map[string][]*basetypes.Node{}
	for typeID, infos := range rawMembers {
		nodes := make([]*basetypes.Node, 0, len(infos))
		for _, m := range infos {
			nodes = append(nodes, &basetypes.Node{
				ID:         m.MethodID,
				Kind:       basetypes.KindMethod,
				Name:       m.Name,
				FilePath:   m.FilePath,
				StartLine:  m.StartLine,
				RepoPrefix: m.RepoPrefix,
				PkgName:    m.RepoPrefix,
			})
		}
		methodsByType[typeID] = nodes
	}

	// implementorsByIface: interface node ID → implementing type node
	// IDs. Pull only EdgeImplements; the From IDs are kept as-is for the
	// later impl filter (Unimplemented*).
	implementorsByIface := map[string][]string{}
	var registrations []*basetypes.Edge
	for e := range g.EdgesByKind(basetypes.EdgeImplements) {
		if e == nil {
			continue
		}
		implementorsByIface[e.To] = append(implementorsByIface[e.To], e.From)
	}
	for e := range g.EdgesByKind(basetypes.EdgeCalls) {
		if e == nil || e.Meta == nil {
			continue
		}
		if svc, _ := e.Meta["grpc_register_service"].(string); svc != "" {
			registrations = append(registrations, e)
		}
	}

	idx := &grpcHandlerIndex{
		registration: map[string][]*basetypes.Node{},
		iface:        map[string][]*basetypes.Node{},
	}

	// Prefetch the From nodes for every registration call so the
	// per-registration repo / dir lookup collapses to a single batch
	// GetNodesByIDs on disk backends.
	regFromIDs := make([]string, 0, len(registrations))
	for _, e := range registrations {
		if e.From != "" {
			regFromIDs = append(regFromIDs, e.From)
		}
	}
	regFromNodes := g.GetNodesByIDs(regFromIDs)

	// Signal 1: registration calls. Resolve the impl type named by the
	// registration's second argument, then index its methods.
	for _, e := range registrations {
		service, _ := e.Meta["grpc_register_service"].(string)
		implType, _ := e.Meta["grpc_register_impl"].(string)
		if service == "" || implType == "" {
			continue
		}
		regRepo, regDir := "", ""
		if from := regFromNodes[e.From]; from != nil {
			regRepo = from.PkgName
			regDir = grpcParentDir(from.FilePath)
		}
		typeNode := pickGRPCType(typesByName[implType], regRepo, regDir)
		if typeNode == nil {
			continue
		}
		idx.registration[service] = append(idx.registration[service], methodsByType[typeNode.ID]...)
	}

	// Prefetch every implementor type referenced by a `<Service>Server`
	// interface so the per-implementor GetNode in Signal 2 collapses to
	// a batch.
	implTypeIDs := make(map[string]struct{})
	for name, ifaceNodes := range ifacesByName {
		const sfx = "Server"
		if len(name) <= len(sfx) || !strings.HasSuffix(name, sfx) {
			continue
		}
		for _, ifn := range ifaceNodes {
			for _, typeID := range implementorsByIface[ifn.ID] {
				if typeID != "" {
					implTypeIDs[typeID] = struct{}{}
				}
			}
		}
	}
	implTypeList := make([]string, 0, len(implTypeIDs))
	for id := range implTypeIDs {
		implTypeList = append(implTypeList, id)
	}
	implTypeNodes := g.GetNodesByIDs(implTypeList)

	// Signal 2: the `<Service>Server` interface and the concrete types
	// that implement it. The generated `Unimplemented<Service>Server`
	// stub also implements the interface — skip it so the fallback
	// lands on a real handler, not a "not implemented" stub.
	for name, ifaceNodes := range ifacesByName {
		const sfx = "Server"
		if len(name) <= len(sfx) || !strings.HasSuffix(name, sfx) {
			continue
		}
		service := name[:len(name)-len(sfx)]
		for _, ifn := range ifaceNodes {
			for _, typeID := range implementorsByIface[ifn.ID] {
				tn := implTypeNodes[typeID]
				if tn == nil || strings.HasPrefix(tn.Name, "Unimplemented") {
					continue
				}
				idx.iface[service] = append(idx.iface[service], methodsByType[typeID]...)
			}
		}
	}

	return idx
}

// pickGRPCType 从同名候选中为注册调用选择 impl 类型节点：
// 优先精确同目录匹配，其次唯一同仓库匹配。歧义时返回 nil。
func pickGRPCType(candidates []*basetypes.Node, repo, dir string) *basetypes.Node {
	switch len(candidates) {
	case 0:
		return nil
	case 1:
		return candidates[0]
	}
	var sameRepo []*basetypes.Node
	for _, n := range candidates {
		if dir != "" && grpcParentDir(n.FilePath) == dir {
			return n
		}
		if repo != "" && n.PkgName == repo {
			sameRepo = append(sameRepo, n)
		}
	}
	if len(sameRepo) == 1 {
		return sameRepo[0]
	}
	return nil
}

// pickGRPCHandler 从某服务的候选方法中将名为 name 的 handler 选出来，
// 优先唯一同仓库匹配，其次唯一全量匹配。未匹配到或结果歧义时返回 nil。
func pickGRPCHandler(methods []*basetypes.Node, name, callerRepo string) *basetypes.Node {
	var all, sameRepo []*basetypes.Node
	seen := map[string]bool{}
	for _, m := range methods {
		if m == nil || m.Name != name || seen[m.ID] {
			continue
		}
		seen[m.ID] = true
		all = append(all, m)
		if callerRepo != "" && m.PkgName == callerRepo {
			sameRepo = append(sameRepo, m)
		}
	}
	if len(sameRepo) == 1 {
		return sameRepo[0]
	}
	if len(sameRepo) == 0 && len(all) == 1 {
		return all[0]
	}
	return nil
}

// grpcParentDir 返回图文件路径中以斜杠分隔的父目录。
// 图路径已经过斜杠归一化，因此纯字节扫描在所有操作系统上都是正确的。
func grpcParentDir(path string) string {
	if i := strings.LastIndexByte(path, '/'); i >= 0 {
		return path[:i]
	}
	return ""
}

// memberMethodInfosByType returns the storage layer's per-type member
// method projection verbatim. Routed through MemberMethodsByType when
// the backend implements it; falls back to an EdgesByKind +
// per-edge GetNode walk that synthesises matching info rows.
func memberMethodInfosByType(g graph_store.Store) map[string][]graph_store.MemberMethodInfo {
	if cap, ok := g.(graph_store.MemberMethodsByType); ok {
		return cap.MemberMethodsByType()
	}
	out := map[string][]graph_store.MemberMethodInfo{}
	for e := range g.EdgesByKind(basetypes.EdgeMemberOf) {
		method := g.GetNode(e.From)
		if method == nil || method.Kind != basetypes.KindMethod {
			continue
		}
		out[e.To] = append(out[e.To], graph_store.MemberMethodInfo{
			MethodID:   method.ID,
			Name:       method.Name,
			FilePath:   method.FilePath,
			StartLine:  method.StartLine,
			RepoPrefix: method.PkgName,
		})
	}
	return out
}

// nodesByKindsOrAll returns every node whose Kind is in the given
// set, using the NodesByKindsScanner capability when the backend
// implements it (a single kind-IN scan) and falling back to
// AllNodes + Go-side filter otherwise.
func nodesByKindsOrAll(g graph_store.Store, kinds ...basetypes.NodeKind) []*basetypes.Node {
	if scan, ok := g.(graph_store.NodesByKindsScanner); ok {
		return scan.NodesByKinds(kinds)
	}
	set := make(map[basetypes.NodeKind]struct{}, len(kinds))
	for _, k := range kinds {
		set[k] = struct{}{}
	}
	var out []*basetypes.Node
	for _, n := range g.AllNodes() {
		if n == nil {
			continue
		}
		if _, ok := set[n.Kind]; ok {
			out = append(out, n)
		}
	}
	return out
}
