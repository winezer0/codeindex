package resolver

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// ResolveTemporalCalls 是 Temporal workflow → activity 分派层（N35）的图级物化
// pass。它完成两项互补工作：
//
//  1. 角色打标。在每个被 SDK 视作 workflow / activity 的节点上打 `temporal_role`
//     （取值为 "workflow" / "activity" / "activity_interface" /
//     "workflow_interface" / "signal" / "query" / "update" 之一）。发现使用两个
//     信号：(a) Go 的 `worker.RegisterActivity(F)` / `RegisterWorkflow(F)` 调用，
//     由 Go 抽取器作为携带 `Meta[basetypes.MetaVia]="temporal.register"` 与
//     `Meta["temporal_name"]=<F>` 的 EdgeCalls 边发出；(b) Java 的
//     `@ActivityInterface` / `@WorkflowInterface` / `@SignalMethod` /
//     `@QueryMethod` / `@UpdateMethod` 注解，由 Java 抽取器作为指向一个已知合成
//     注解节点的 EdgeAnnotated 边发出。对 Java 接口注解，角色经由 EdgeImplements
//     + 名称匹配传播到每个实现者的对应方法——这使查询能以扁平视图看到"本代码库中
//     的每个 activity 方法"，而无需重新遍历接口链。
//
//  2. stub 调用解析。每个 Go `workflow.ExecuteActivity(ctx, F, ...)` 调用都被发出
//     为一条指向 `UNRS::temporal::<kind>::<name>` 占位符的 EdgeCalls 边，携带
//     `Meta[basetypes.MetaVia]="temporal.stub"`。本 pass 把每条这样的边改写为指向 worker 以该名
//     注册的函数。Java 侧已由常规接口分派解析（`stub.someMethod()` 是对
//     `@ActivityInterface` 类型的调用；既有 AST resolver 将其落到接口方法上，而
//     EdgeImplements 连接到 impl）；步骤 1 中的角色标签是 Java 仅需的额外信息面。
//
// 本 pass 为全量重算且幂等：每条 temporal.stub 边的目标在每次调用时都从其自身的
// `temporal_name` meta 重新计算，故对增量安全——对 workflow 或 activity 任一文件
// 重建索引后 meta 保持不变，下一 pass 会重新落地（或取消落地）该边。
// graph.ReindexEdge 保持 out/in 桶一致。其目标已不在图中的边会被重置回占位符，并
// 丢失其解析等级 metadata。
//
// 在每个已运行 InferImplements 的 resolver settle 点运行（使 Java 接口 → impl 链
// 拥有其 EdgeImplements 边），并在 ResolveGRPCStubCalls 之后运行（使两个 SDK pass
// 共享相同的后置条件）。
//
// 返回 pass 之后指向已解析 handler 的 temporal.stub 边数量。
func ResolveTemporalCalls(g graph_store.Store) int {
	if g == nil {
		return 0
	}
	// Serialise against other graph-wide passes that mutate Node.Meta
	// (markTestSymbolsAndEmitEdges, detectClonesAndEmitEdges,
	// reach.BuildIndex). stampTemporalRole below writes n.Meta on
	// existing graph nodes; without this lock a concurrent reader
	// (e.g. clone detection invoked from indexFile) trips the runtime's
	// "concurrent map read and map write" check.
	mu := g.ResolveMutex()
	mu.Lock()
	defer mu.Unlock()

	// Wrapper-following pre-pass: synthesise temporal.stub edges at callers of
	// wrapper functions that forward a parameter as the Temporal dispatch name.
	// Must run before the stub-collection sweep so the freshly synthesised stubs
	// are picked up and resolved by the existing loop below. Iterate to a
	// fixpoint: each pass may turn a caller into a newly-discovered transitive
	// wrapper (a stub stamped temporal_name_param), which the next pass follows
	// up another hop — depth>1 wrapper chains resolve this way. The pass is
	// idempotent (temporalWrapperStubExists guards re-emission), so it
	// terminates once no fresh stub is added; the bound caps pathological
	// chains.
	for i := 0; i < 16; i++ {
		if resolveTemporalWrapperCalls(g) == 0 {
			break
		}
	}

	// Executor-field pre-pass: rewrite struct-field dispatch stubs to the
	// literal name supplied at the executor's construction site. Also runs
	// before the sweep so the rewritten stubs resolve below.
	resolveTemporalExecutorFields(g)

	// Single sweep over EdgeCalls — the largest edge class — collecting
	// both the temporal.register edges (index inputs) and the
	// temporal.stub edges (edges to resolve), instead of scanning it once
	// per concern. The From IDs of stub edges are gathered so the
	// per-edge caller lookup below collapses to one batch fetch.
	type stubEdge struct {
		edge       *basetypes.Edge
		kind, name string
	}
	var stubs []stubEdge
	var registerEdges []*basetypes.Edge
	fromIDSet := map[string]struct{}{}
	for e := range g.EdgesByKind(basetypes.EdgeCalls) {
		if e == nil || e.Meta == nil {
			continue
		}
		switch v, _ := e.Meta[basetypes.MetaVia].(string); v {
		case basetypes.ViaTemporalRegister:
			registerEdges = append(registerEdges, e)
		case basetypes.ViaTemporalStub, basetypes.ViaTemporalStart:
			// temporal.stub is a workflow→activity / workflow→child-workflow
			// dispatch; temporal.start is a service→workflow start
			// (client.ExecuteWorkflow / SignalWithStartWorkflow). Both
			// resolve the same way — rewrite to the registered handler /
			// workflow found by <kind>::<name>.
			kind, _ := e.Meta[basetypes.MetaTemporalKind].(string)
			name, _ := e.Meta[basetypes.MetaTemporalName].(string)
			if kind == "" || name == "" {
				continue
			}
			stubs = append(stubs, stubEdge{edge: e, kind: kind, name: name})
			if e.From != "" {
				fromIDSet[e.From] = struct{}{}
			}
		}
	}

	// Probe the (smaller) annotation class for Java temporal tags.
	var annotatedEdges []*basetypes.Edge
	for e := range g.EdgesByKind(basetypes.EdgeAnnotated) {
		if e == nil {
			continue
		}
		if r, m := temporalRoleForJavaAnnotation(e.To); r == "" && m == "" {
			continue
		}
		annotatedEdges = append(annotatedEdges, e)
	}

	// Early-out: a graph with no Temporal register / stub / annotation
	// edges (the common case for most repos) skips all node fetches,
	// index building, role stamping, and Java propagation entirely — the
	// pass costs only the two EdgesByKind scans above.
	if len(registerEdges) == 0 && len(stubs) == 0 && len(annotatedEdges) == 0 {
		return 0
	}

	idx := buildTemporalIndex(g, registerEdges, annotatedEdges)
	resolved := 0
	var reindexBatch []graph_store.EdgeReindex
	fromList := make([]string, 0, len(fromIDSet))
	for id := range fromIDSet {
		fromList = append(fromList, id)
	}
	callerNodes := g.GetNodesByIDs(fromList)

	// Const-dereference map: a dispatch named through a string const
	// (`const ChargeCardActivity = "ChargeCard"`) reaches the resolver as
	// the identifier "ChargeCardActivity"; map it to the literal value so
	// the lookup keys on the registered name. Built once from the
	// queryable constant_values sidecar.
	stubNames := make([]string, 0, len(stubs))
	for _, s := range stubs {
		stubNames = append(stubNames, s.name)
		// Env-default const reference: the helper's default argument was a
		// constant NAME (`GetEnvOrDefault(KEY, config.ACTIVITY_NAME_DEFAULT)`),
		// recorded as `temporal_default_const`. Include it so the deref map
		// resolves it to its literal value alongside the dispatch names.
		if cn, _ := s.edge.Meta["temporal_default_const"].(string); cn != "" {
			stubNames = append(stubNames, cn)
		}
	}
	derefByName := buildConstDerefMap(g, stubNames)

	for _, s := range stubs {
		e := s.edge
		callerRepo := ""
		callerLang := ""
		if from := callerNodes[e.From]; from != nil {
			callerRepo = from.PkgName
			callerLang = from.Language
		}
		handlerID, origin, conf := idx.lookup(s.kind, s.name, callerRepo, callerLang)
		// When the direct name didn't resolve, try dereferencing it as a
		// string constant and re-looking-up under the literal value. The
		// deref value is computed up front so it also feeds the
		// cross-language join below (a Java const-ref dispatch through
		// `Constants.X` derefs X to the literal, then matches the Go
		// workflow of that name across the type-system boundary).
		constDeref := ""
		derefVal := ""
		if v, ok := derefByName[s.name]; ok && v != "" {
			derefVal = v
		}
		if handlerID == "" && derefVal != "" {
			if hID, o, c := idx.lookup(s.kind, derefVal, callerRepo, callerLang); hID != "" {
				handlerID, origin, conf = hID, o, c
				constDeref = derefVal
			}
		}
		// Env-default const reference: the env-helper's default argument was a
		// constant reference (`GetEnvOrDefault(KEY, config.ACTIVITY_NAME_DEFAULT)`),
		// recorded as `temporal_default_const`. Substitute the constant's literal
		// VALUE through the deref map (register-confirmed candidates), then look
		// it up. The env-default tier override below keeps the edge at the
		// const_ref tier (inferred, visible) regardless of how it resolved.
		if handlerID == "" {
			if cn, _ := e.Meta["temporal_default_const"].(string); cn != "" {
				if v, ok := derefByName[cn]; ok && v != "" {
					if id, o, c := idx.lookup(s.kind, v, callerRepo, callerLang); id != "" {
						handlerID, origin, conf = id, o, c
						e.Meta["temporal_const_value"] = v
					}
				}
			}
		}

		// Convention fallback: dispatch to an activity/workflow FUNCTION
		// by name when the worker registers it elsewhere (unregistered
		// here) — Pattern 2 / Stage 1.2. Try the dispatch name, then its
		// const-deref value. Landed at the inferred tier (name convention,
		// not a register-confirmed binding). Tried before the cross-language
		// join: a same-language convention match is a stronger signal than a
		// speculative by-string match across a type-system boundary.
		convention := false
		if handlerID == "" {
			candNames := []string{s.name}
			if v, ok := derefByName[s.name]; ok && v != "" && v != s.name {
				candNames = append(candNames, v)
			}
			for _, nm := range candNames {
				if id := idx.lookupConvention(s.kind, nm, callerRepo, callerLang); id != "" {
					handlerID, origin, conf = id, basetypes.OriginASTInferred, 0.6
					convention = true
					if nm != s.name {
						constDeref = nm
					}
					break
				}
			}
		}

		// Cross-language join: a consumer (typically a temporal.start, e.g.
		// a Java service starting a Go workflow) with no same-language
		// handler is matched to a unique other-language candidate by
		// canonical name, at the speculative tier.
		crossLang := false
		if handlerID == "" {
			matchName := s.name
			if derefVal != "" {
				matchName = derefVal
			}
			if hID, ok := idx.lookupCrossLang(s.kind, matchName, callerLang); ok {
				handlerID = hID
				origin = basetypes.OriginSpeculative
				conf = temporalCrossLangConfidence
				crossLang = true
				if derefVal != "" {
					constDeref = derefVal
				}
			}
		}

		// Exact-name signature-gated fallback (Cat 4): a PascalCase dispatch
		// whose target is a same-named, unregistered, non-suffixed function.
		// Gated on exact name + a kind-matching Temporal signature + a unique
		// candidate; landed speculative + hidden. Last resort, so it runs
		// only after register / const-deref / cross-language all abstained.
		exactSig := false
		if handlerID == "" {
			matchName := s.name
			if constDeref != "" {
				matchName = constDeref
			}
			if id := idx.lookupExactSig(s.kind, matchName, callerRepo); id != "" {
				handlerID = id
				origin = basetypes.OriginSpeculative
				conf = temporalExactSigConfidence
				exactSig = true
			}
		}

		// When the dispatch name came from an env-var-with-literal-default
		// variable (env_default) or from tracing a bare local dispatch
		// variable to its last assignment (var_trace), the value is a
		// best-guess. HOW it was recognised decides the tier:
		//   - "allowlist" / "os_getenv" / "const_ref": confident it IS an
		//     env-with-default — inferred tier (0.6, visible).
		//   - "heuristic" / var_trace / unknown: a guess — hidden speculative
		//     tier (0.4), where the optional LLM cleaning pass can prune it.
		envDefault := false
		envSource := ""
		switch v, _ := e.Meta["temporal_name_origin"].(string); v {
		case "env_default", "var_trace":
			envDefault = true
			envSource, _ = e.Meta["temporal_env_source"].(string)
		}
		envSpeculative := envDefault && envSource != "allowlist" && envSource != "os_getenv" && envSource != "const_ref"
		if handlerID != "" && envDefault {
			if envSpeculative {
				origin = basetypes.OriginSpeculative
				conf = temporalEnvDefaultConfidence
			} else {
				origin = basetypes.OriginASTInferred
				conf = temporalEnvDefaultInferredConfidence
			}
		}

		want := handlerID
		if want == "" {
			want = temporalStubPlaceholder(s.kind, s.name)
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
			e.Meta["temporal_resolution"] = origin
			if envSpeculative || crossLang || exactSig {
				e.Meta[basetypes.MetaSpeculative] = true
			}
			if crossLang {
				e.Meta["temporal_cross_lang"] = true
			} else {
				delete(e.Meta, "temporal_cross_lang")
			}
			if exactSig {
				e.Meta["temporal_resolution_via"] = "exact_sig"
			} else if convention {
				e.Meta["temporal_resolution_via"] = "convention"
			} else {
				delete(e.Meta, "temporal_resolution_via")
			}
			if constDeref != "" {
				e.Meta["temporal_const_deref"] = constDeref
			} else {
				delete(e.Meta, "temporal_const_deref")
			}
			StampSynthesized(e, SynthTemporalStub)
			resolved++
		} else {
			e.Origin = ""
			e.Confidence = 0
			e.ConfidenceLabel = ""
			delete(e.Meta, "temporal_resolution")
			delete(e.Meta, basetypes.MetaSpeculative)
			delete(e.Meta, "temporal_const_deref")
			delete(e.Meta, "temporal_cross_lang")
			delete(e.Meta, "temporal_resolution_via")
			UnstampSynthesized(e)
		}
		reindexBatch = append(reindexBatch, graph_store.EdgeReindex{Edge: e, OldTo: oldTo})
	}
	if len(reindexBatch) > 0 {
		g.ReindexEdges(reindexBatch)
	}
	// Link Java consumers (workflow starts / signals / queries) to the Go
	// workflows and handlers they target, by shared canonical name. Runs
	// last: it reads temporal_role / temporal_name meta stamped by the
	// sweep above and the via=temporal.handler edges emitted by the Go
	// extractor. Additive — graph.AddEdge dedupes.
	resolveTemporalCrossLanguage(g)
	return resolved
}
