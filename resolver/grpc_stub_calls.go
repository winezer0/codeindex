package resolver

import (
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/parser/basetypes"
)

// grpcStubPrefix is the placeholder namespace the Go extractor emits
// for a gRPC client-stub call it can't land locally
// (`unresolved::grpc::<Service>::<Method>`).
const grpcStubPrefix = unresolvedPrefix + "grpc::"

// ResolveGRPCStubCalls 是 gRPC stub-call 层（M4）的图级物化 pass。它把每条
// gRPC 客户端 stub 方法调用——由 Go 抽取器作为一条 EdgeCalls 边发出，指向
// `unresolved::grpc::<Service>::<Method>` 占位符，携带
// `Meta["via"]="grpc.stub"` 以及 `grpc_service` / `grpc_method`——落到实现该
// RPC 的服务端 handler 方法上。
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
//     EdgeImplements 它的具体类型（由 InferImplements 物化，跳过生成的
//     `Unimplemented*` stub 类型）。解析后的边运行在 ast_inferred 等级。
//
// 本 pass 为全量重算且幂等：每条 grpc.stub 边的目标都从其自身的
// `grpc_service` / `grpc_method` meta 重新计算，故对增量安全——客户端或服务端
// 任一文件重建索引后 meta 保持不变，下一 pass 会重新落地（或取消落地）该边。
// graph.ReindexEdge 保持 out/in 桶一致。其 handler 已不在图中的边会被重置回
// 占位符，并丢失其解析等级 metadata。
//
// 在每个已运行 InferImplements 的 resolver settle 点运行（使信号 2 拥有其
// EdgeImplements 边），并在 DetectCrossRepoEdges 之前运行（使跨仓库 gRPC 调用
// 获得其对应的 cross_repo_calls 边）。
//
// 返回 pass 之后指向已解析 handler 的 grpc.stub 边数量。
func ResolveGRPCStubCalls(g graph_store.Store) int {
	if g == nil {
		return 0
	}

	idx := buildGRPCHandlerIndex(g)
	resolved := 0
	var reindexBatch []graph_store.EdgeReindex
	// First pass: collect every grpc.stub edge plus the From IDs we'll
	// need to read RepoPrefix off, so the per-edge GetNode below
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
		if v, _ := e.Meta["via"].(string); v != "grpc.stub" {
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
			callerRepo = from.RepoPrefix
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
			e.ConfidenceLabel = basetypes.ConfidenceLabelFor(basetypes.EdgeCalls, conf)
			e.Meta["grpc_resolution"] = origin
			StampSynthesized(e, SynthGRPCStub)
			resolved++
		} else {
			// Re-orphaned (handler removed since the last pass): drop the
			// resolution-tier metadata so the edge reads as a plain
			// unresolved placeholder again.
			e.Origin = ""
			e.Confidence = 0
			e.ConfidenceLabel = ""
			delete(e.Meta, "grpc_resolution")
			UnstampSynthesized(e)
		}
		reindexBatch = append(reindexBatch, graph_store.EdgeReindex{Edge: e, OldTo: oldTo})
	}
	if len(reindexBatch) > 0 {
		g.ReindexEdges(reindexBatch)
	}
	return resolved
}

// grpcStubPlaceholder is the canonical placeholder target for an
// unresolved gRPC stub call.
func grpcStubPlaceholder(service, method string) string {
	return grpcStubPrefix + service + "::" + method
}

// grpcHandlerIndex maps a gRPC service name to candidate handler method
// nodes, discovered via the registration and interface signals.
type grpcHandlerIndex struct {
	registration map[string][]*basetypes.Node // service → impl method nodes (ast_resolved)
	iface        map[string][]*basetypes.Node // service → impl method nodes (ast_inferred)
}

// lookup returns the handler node ID for (service, method), preferring
// the registration signal over the interface signal and a same-repo
// candidate over a cross-repo one. Returns ("", "", 0) when no unique
// handler is found.
func (idx *grpcHandlerIndex) lookup(service, method, callerRepo string) (id, origin string, confidence float64) {
	if n := pickGRPCHandler(idx.registration[service], method, callerRepo); n != nil {
		return n.ID, basetypes.OriginASTResolved, 0.9
	}
	if n := pickGRPCHandler(idx.iface[service], method, callerRepo); n != nil {
		return n.ID, basetypes.OriginASTInferred, 0.7
	}
	return "", "", 0
}

// buildGRPCHandlerIndex walks the graph once and indexes server-side
// gRPC handler methods by service, via both discovery signals.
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
			regRepo = from.RepoPrefix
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

// pickGRPCType selects the impl type node for a registration call from
// same-name candidates: an exact same-directory match wins outright,
// then a unique same-repo match. Returns nil when ambiguous.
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
		if repo != "" && n.RepoPrefix == repo {
			sameRepo = append(sameRepo, n)
		}
	}
	if len(sameRepo) == 1 {
		return sameRepo[0]
	}
	return nil
}

// pickGRPCHandler selects the handler method named `name` from a
// service's candidate methods, preferring a unique same-repo match,
// then a unique match overall. Returns nil when no candidate matches
// or the choice is ambiguous.
func pickGRPCHandler(methods []*basetypes.Node, name, callerRepo string) *basetypes.Node {
	var all, sameRepo []*basetypes.Node
	seen := map[string]bool{}
	for _, m := range methods {
		if m == nil || m.Name != name || seen[m.ID] {
			continue
		}
		seen[m.ID] = true
		all = append(all, m)
		if callerRepo != "" && m.RepoPrefix == callerRepo {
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

// grpcParentDir returns the slash-separated parent directory of a graph
// file path. Graph paths are slash-normalised, so a plain byte scan is
// correct on every OS.
func grpcParentDir(path string) string {
	if i := strings.LastIndexByte(path, '/'); i >= 0 {
		return path[:i]
	}
	return ""
}
