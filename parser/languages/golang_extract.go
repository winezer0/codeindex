package languages

import (
	"strings"

	"github.com/winezer0/codeindex/parser/basetypes"
	"github.com/winezer0/codeindex/parser/prequery"
)

func (e *GoExtractor) Extract(filePath string, src []byte) (*basetypes.ExtractionResult, error) {
	tree, err := prequery.ParseFile(src, e.lang)
	if err != nil {
		return nil, err
	}
	// Wrap in a ref-counted handle and stamp it on the result so the
	// indexer can hand it to contract enrichers. The wrapper owns
	// the tree from here; callers Release() once they're done. We
	// don't defer Close — closing happens in the indexer after the
	// contract pass releases its ref.
	pt := basetypes.NewParseTree(tree, src, "go")
	result := &basetypes.ExtractionResult{Tree: pt}

	root := tree.RootNode()

	fileNode := &basetypes.Node{
		ID:        filePath,
		Kind:      basetypes.KindFile,
		Name:      filePath,
		FilePath:  filePath,
		StartLine: 1,
		EndLine:   int(root.EndPoint().Row) + 1,
		Language:  "go",
	}
	fileID := fileNode.ID
	result.Nodes = append(result.Nodes, fileNode)

	imports := map[string]string{} // alias → importPath
	// Local alias the Temporal workflow package is imported under in this
	// file (default "workflow"; "" when not imported). The receiver-gated
	// temporal detectors canonicalise a matching receiver to "workflow" so
	// an aliased `import wf "go.temporal.io/sdk/workflow"` is recognised.
	wfAlias := goWorkflowReceiverAlias(root, src)
	tenv := make(typeEnv)
	// paramsByFunc: enclosing-function ID → (param/receiver name → type).
	// Function parameters and method receivers shadow file-wide tenv at
	// call resolution time so each function's locals stay sandboxed.
	paramsByFunc := map[string]typeEnv{}
	// paramNamesByFunc: function/method ID → set of ALL its parameter
	// names (paramsByFunc only keeps params with non-builtin types). Used
	// by the Temporal wrapper detector to recognise a dispatch whose name
	// is a forwarded parameter.
	paramNamesByFunc := map[string]map[string]bool{}
	// seenIDs: per-file node-ID collision set. Two declarations that build
	// the same base ID (e.g. two func init()) both survive as distinct nodes
	// via a line suffix instead of one silently overwriting the other.
	seenIDs := map[string]bool{}
	seenTypeName := map[string]bool{} // dedup when alias + typedef match same name

	var calls []goDeferredCall
	// grpcStubVars maps a local variable name to the gRPC service it is
	// a client stub for, seeded from `v := pkg.New<Service>Client(conn)`
	// short-var declarations. Lets `v.Method(...)` call sites resolve as
	// gRPC stub calls in the post-pass below.
	grpcStubVars := map[string]string{}
	var typeRefs []goDeferredTypeRef
	var instantiates []goDeferredTypeRef
	var valueSels []goDeferredValueSel
	var valueIdents []goDeferredValueIdent
	var fieldValSels []goDeferredValueSel
	var fieldValIdents []goDeferredValueIdent
	var observabilityEvents []goObservabilityEvent
	var pubsubCandidates []goPubsubCandidate
	var stringEvents []goStringEvent
	var flagEvents []goFlagEvent
	var configEvents []goConfigEvent
	var sqlEvents []goSQLEvent
	// writes buffers selector LHS of assignment / inc / dec
	// statements. Emitted in the post-pass once funcRanges and tenv
	// are settled so each EdgeWrites is attributed to its enclosing
	// function and (when known) carries the receiver type for the
	// resolver to land on the right field node.
	var writes []goDeferredValueSel
	var executorFields []goExecutorField

	prequery.EachMatch(e.qAll, root, src, func(m prequery.QueryResult) {
		switch {

		// Package: just a marker; not emitted as a graph node.
		case m.Captures["pkg.name"] != nil:
			// No-op (the package name is not currently surfaced as a node).

		case m.Captures["func.def"] != nil:
			e.emitFunction(m, filePath, fileID, src, result, paramsByFunc, paramNamesByFunc, imports, seenIDs)

		case m.Captures["method.def"] != nil:
			e.emitMethod(m, filePath, fileID, src, result, paramsByFunc, paramNamesByFunc, imports, seenIDs)

		case m.Captures["typedef.def"] != nil:
			e.emitTypeDecl(m, filePath, fileID, src, result, seenTypeName)

		case m.Captures["alias.def"] != nil:
			e.emitTypeAlias(m, filePath, fileID, src, result, seenTypeName)

		case m.Captures["import.spec"] != nil:
			e.emitImport(m, filePath, fileID, result, imports, fileNode)

		case m.Captures["call.expr"] != nil:
			expr := m.Captures["call.expr"]
			callName := m.Captures["call.name"].Text
			dc := goDeferredCall{
				callName:    callName,
				line:        expr.StartLine + 1,
				spawn:       isGoroutineSpawn(expr.Node),
				returnUsage: classifyReturnUsage(expr.Node, src, goReturnUsageSpec),
				callNode:    expr.Node,
			}
			if svc, argNode, ok := grpcRegisterArgNode(expr.Node, callName); ok {
				dc.grpcRegService, dc.grpcRegArgNode = svc, argNode
			}
			calls = append(calls, dc)

		case m.Captures["callm.expr"] != nil:
			expr := m.Captures["callm.expr"]
			method := m.Captures["callm.method"].Text
			receiver := m.Captures["callm.receiver"].Text
			dc := goDeferredCall{
				method:      method,
				receiver:    receiver,
				line:        expr.StartLine + 1,
				isSelector:  true,
				spawn:       isGoroutineSpawn(expr.Node),
				returnUsage: classifyReturnUsage(expr.Node, src, goReturnUsageSpec),
				callNode:    expr.Node,
			}
			dc.callNode = expr.Node
			if svc, argNode, ok := grpcRegisterArgNode(expr.Node, method); ok {
				dc.grpcRegService, dc.grpcRegArgNode = svc, argNode
			}
			// Temporal workflow → activity dispatch:
			// `workflow.ExecuteActivity(ctx, X, ...)` etc. Canonicalise an
			// aliased workflow-package receiver (e.g. `wf`) to "workflow"
			// so the receiver-gated detectors recognise it.
			tempRecv := goCanonicalWorkflowReceiver(receiver, wfAlias)
			if kind, local, ok := goTemporalDispatchKind(tempRecv, method); ok {
				argNode := goTemporalDispatchArg(expr.Node)
				if name := goTemporalNameFromExpr(argNode, src); name != "" {
					dc.tempKind = kind
					dc.tempName = name
					dc.tempLocal = local
					// Env-default refinement: when the name is a bare local
					// variable, try to resolve it to an env-var-with-literal
					// -default so the dispatch lands on the default activity.
					if argNode != nil && argNode.Type() == "identifier" {
						if litDef, constName, source, ok := goTemporalEnvDefaultName(expr.Node, name, src, e.envHelperExtra); ok {
							dc.tempEnvDefault = true
							dc.tempEnvSource = source
							if constName != "" {
								// Const-reference default: keep temporal_name as the
								// dispatch variable; the resolver substitutes the
								// constant's literal value via temporal_default_const.
								dc.tempDefaultConst = constName
							} else {
								dc.tempName = litDef
							}
						} else if lit, cn, ok := goTemporalVarTrace(expr.Node, name, src); ok {
							// Variable tracing (Cat 2): the dispatch name is a bare
							// local var assigned a string literal, a const
							// reference, or a no-arg const-returning func. Emit the
							// traced value as the dispatch name — a literal resolves
							// directly; a const NAME is dereferenced by the
							// resolver's const-deref map (a non-const name simply
							// fails to deref and stays a broken_dispatch).
							switch {
							case lit != "":
								dc.tempName = lit
							case cn != "":
								dc.tempName = cn
							}
							dc.tempVarTrace = true
						}
					}
				}
			} else if kind, plural, ok := goTemporalRegisterKind(method); ok {
				// Temporal worker registration:
				// `w.RegisterActivity(F)` etc.
				if plural {
					// `w.RegisterActivities(&MyActivities{})` — every
					// exported method of the struct becomes an activity.
					// tempName carries the struct TYPE name; the resolver
					// promotes the methods.
					if st := goTemporalRegisterStructType(expr.Node, src); st != "" {
						dc.tempKind = "register_" + kind
						dc.tempName = st
						dc.tempRegisterPlural = true
					}
				} else if name := goTemporalRegisterName(expr.Node, src); name != "" {
					dc.tempKind = "register_" + kind
					dc.tempName = name
					// RegisterActivityWithOptions / RegisterWorkflowWithOptions
					// may override the registered name via
					// RegisterOptions{Name: "..."} — that is the name a
					// dispatch matches against, so capture it as the index key.
					if override := goTemporalRegisterNameOverride(expr.Node, src); override != "" {
						dc.tempRegisteredName = override
					}
				}
			} else if hkind, ok := goTemporalHandlerKind(tempRecv, method); ok {
				// Temporal in-workflow handler declaration:
				// `workflow.SetQueryHandler(ctx, "name", fn)` etc.
				if name := goTemporalHandlerName(expr.Node, src); name != "" {
					dc.tempHandlerKind = hkind
					dc.tempName = name
				}
			} else if okind, namePos, ok := goTemporalSignalQueryOutKind(tempRecv, method); ok {
				// Outbound signal-send / query-call against a running
				// workflow: SignalExternalWorkflow / SignalWorkflow /
				// QueryWorkflow. The name is the 4th positional literal.
				if name := goTemporalNthStringLiteralArg(expr.Node, namePos, src); name != "" {
					dc.tempOutKind = okind
					dc.tempName = name
				}
			} else if wfPos, ok := goTemporalStartKind(method); ok {
				// Service-side workflow START: client.ExecuteWorkflow /
				// SignalWithStartWorkflow. The workflow is the wfPos-th
				// positional arg (a func ref, selector, or string type name).
				if name := goTemporalNthArgName(expr.Node, wfPos, src); name != "" {
					dc.tempStartName = name
				}
			}
			calls = append(calls, dc)
			if name, ok := detectGoLogEvent(expr.Node, method, src); ok {
				observabilityEvents = append(observabilityEvents, goObservabilityEvent{
					method: method,
					name:   name,
					line:   expr.StartLine + 1,
				})
			}
			if cand, ok := detectGoPubsubCall(expr.Node, method, src); ok {
				pubsubCandidates = append(pubsubCandidates, cand)
			}
			receiverText := m.Captures["callm.receiver"].Text
			if name, ok := detectGoMetric(expr.Node, method, src); ok {
				stringEvents = append(stringEvents, goStringEvent{
					context: stringCtxMetric,
					method:  method,
					value:   name,
					line:    expr.StartLine + 1,
				})
			}
			if msg, ok := detectGoErrorMessage(expr.Node, receiverText, method, src); ok {
				stringEvents = append(stringEvents, goStringEvent{
					context: stringCtxErrorMsg,
					method:  receiverText + "." + method,
					value:   msg,
					line:    expr.StartLine + 1,
				})
			}
			if route, ok := detectGoRoute(expr.Node, method, src); ok {
				stringEvents = append(stringEvents, goStringEvent{
					context: stringCtxRoute,
					method:  method,
					value:   route,
					line:    expr.StartLine + 1,
				})
			}
			if provider, flagName, ok := detectGoFlagCheck(expr.Node, method, src); ok {
				flagEvents = append(flagEvents, goFlagEvent{
					provider: provider,
					method:   method,
					name:     flagName,
					line:     expr.StartLine + 1,
				})
			}
			if source, op, key, ok := detectGoConfigKey(expr.Node, m.Captures["callm.receiver"].Text, method, src); ok {
				// Gate provider-specific classifications on the import
				// set so a `req.GetString("query")` against an mcp
				// request type doesn't get mistaken for a viper read in
				// a file that never imports viper.
				if goConfigSourceImported(source, imports) {
					configEvents = append(configEvents, goConfigEvent{
						source: source,
						op:     op,
						method: method,
						key:    key,
						line:   expr.StartLine + 1,
					})
				}
			}
			if tables, cols, query, ok := detectGoSQLCall(expr.Node, method, src); ok {
				sqlEvents = append(sqlEvents, goSQLEvent{
					method:  method,
					tables:  tables,
					columns: cols,
					query:   query,
					line:    expr.StartLine + 1,
				})
			}

		case m.Captures["var.def"] != nil:
			e.emitVar(m, filePath, fileID, result, tenv)

		case m.Captures["const.def"] != nil:
			e.emitConst(m, filePath, fileID, src, result)

		case m.Captures["svar.def"] != nil:
			e.recordShortVarType(m, src, tenv)
			recordGoGRPCStubVar(m, src, grpcStubVars)

		case m.Captures["comp.expr"] != nil:
			expr := m.Captures["comp.expr"]
			instantiates = append(instantiates, goDeferredTypeRef{
				typeName: m.Captures["comp.type"].Text,
				line:     expr.StartLine + 1,
				kind:     basetypes.EdgeInstantiates,
			})

		case m.Captures["compq.expr"] != nil:
			expr := m.Captures["compq.expr"]
			instantiates = append(instantiates, goDeferredTypeRef{
				typeName: m.Captures["compq.type"].Text,
				pkg:      m.Captures["compq.pkg"].Text,
				line:     expr.StartLine + 1,
				kind:     basetypes.EdgeInstantiates,
			})

		case m.Captures["ftype.decl"] != nil:
			decl := m.Captures["ftype.decl"]
			typeRefs = append(typeRefs, goDeferredTypeRef{
				typeName: m.Captures["ftype.name"].Text,
				line:     decl.StartLine + 1,
				kind:     basetypes.EdgeReferences,
			})

		case m.Captures["ctype.decl"] != nil:
			decl := m.Captures["ctype.decl"]
			typeRefs = append(typeRefs, goDeferredTypeRef{
				typeName: m.Captures["ctype.name"].Text,
				line:     decl.StartLine + 1,
				kind:     basetypes.EdgeReferences,
			})

		case m.Captures["vtype.decl"] != nil:
			decl := m.Captures["vtype.decl"]
			typeRefs = append(typeRefs, goDeferredTypeRef{
				typeName: m.Captures["vtype.name"].Text,
				line:     decl.StartLine + 1,
				kind:     basetypes.EdgeReferences,
			})

		case m.Captures["ptype.decl"] != nil:
			decl := m.Captures["ptype.decl"]
			typeRefs = append(typeRefs, goDeferredTypeRef{
				typeName: m.Captures["ptype.name"].Text,
				line:     decl.StartLine + 1,
				kind:     basetypes.EdgeReferences,
			})

		case m.Captures["assert.decl"] != nil:
			decl := m.Captures["assert.decl"]
			typeRefs = append(typeRefs, goDeferredTypeRef{
				typeName: m.Captures["assert.name"].Text,
				line:     decl.StartLine + 1,
				kind:     basetypes.EdgeReferences,
			})

		case m.Captures["assertq.decl"] != nil:
			decl := m.Captures["assertq.decl"]
			typeRefs = append(typeRefs, goDeferredTypeRef{
				typeName: m.Captures["assertq.name"].Text,
				pkg:      m.Captures["assertq.pkg"].Text,
				line:     decl.StartLine + 1,
				kind:     basetypes.EdgeReferences,
			})

		case m.Captures["selarg.list"] != nil:
			list := m.Captures["selarg.list"]
			valueSels = append(valueSels, goDeferredValueSel{
				field:    m.Captures["selarg.field"].Text,
				receiver: m.Captures["selarg.receiver"].Text,
				line:     list.StartLine + 1,
				kind:     basetypes.EdgeReads,
			})

		case m.Captures["identarg.list"] != nil:
			list := m.Captures["identarg.list"]
			valueIdents = append(valueIdents, goDeferredValueIdent{
				name: m.Captures["identarg.name"].Text,
				line: list.StartLine + 1,
			})

		case m.Captures["fieldval.elem"] != nil:
			elem := m.Captures["fieldval.elem"]
			fieldValIdents = append(fieldValIdents, goDeferredValueIdent{
				name: m.Captures["fieldval.value"].Text,
				line: elem.StartLine + 1,
			})

		case m.Captures["fieldstr.elem"] != nil:
			elem := m.Captures["fieldstr.elem"]
			if typeName := goCompositeLiteralType(elem.Node, src); typeName != "" {
				val := m.Captures["fieldstr.val"].Text
				if len(val) >= 2 && (val[0] == '"' || val[0] == '`') {
					val = val[1 : len(val)-1]
				}
				executorFields = append(executorFields, goExecutorField{
					typeName: typeName,
					field:    m.Captures["fieldstr.key"].Text,
					value:    val,
					line:     elem.StartLine + 1,
				})
			}

		case m.Captures["assign.def"] != nil:
			def := m.Captures["assign.def"]
			writes = append(writes, goDeferredValueSel{
				field:    m.Captures["assign.field"].Text,
				receiver: m.Captures["assign.receiver"].Text,
				line:     def.StartLine + 1,
				kind:     basetypes.EdgeWrites,
			})

		case m.Captures["incsel.def"] != nil:
			def := m.Captures["incsel.def"]
			writes = append(writes, goDeferredValueSel{
				field:    m.Captures["incsel.field"].Text,
				receiver: m.Captures["incsel.receiver"].Text,
				line:     def.StartLine + 1,
				kind:     basetypes.EdgeWrites,
			})

		case m.Captures["decsel.def"] != nil:
			def := m.Captures["decsel.def"]
			writes = append(writes, goDeferredValueSel{
				field:    m.Captures["decsel.field"].Text,
				receiver: m.Captures["decsel.receiver"].Text,
				line:     def.StartLine + 1,
				kind:     basetypes.EdgeWrites,
			})

		case m.Captures["fieldsel.elem"] != nil:
			elem := m.Captures["fieldsel.elem"]
			fieldValSels = append(fieldValSels, goDeferredValueSel{
				field:    m.Captures["fieldsel.method"].Text,
				receiver: m.Captures["fieldsel.receiver"].Text,
				line:     elem.StartLine + 1,
				kind:     basetypes.EdgeReads,
			})

		case m.Captures["retsel.list"] != nil:
			list := m.Captures["retsel.list"]
			valueSels = append(valueSels, goDeferredValueSel{
				field:    m.Captures["retsel.field"].Text,
				receiver: m.Captures["retsel.receiver"].Text,
				line:     list.StartLine + 1,
				kind:     basetypes.EdgeReads,
			})

		case m.Captures["retident.list"] != nil:
			list := m.Captures["retident.list"]
			valueIdents = append(valueIdents, goDeferredValueIdent{
				name: m.Captures["retident.name"].Text,
				line: list.StartLine + 1,
			})
		}
	})

	// All function/method nodes have been emitted; now map call sites to
	// their enclosing definition.
	funcRanges := buildFuncRanges(result)
	localFuncID := func(name string) string {
		if name == "" {
			return ""
		}
		for _, n := range result.Nodes {
			if n == nil {
				continue
			}
			if n.Kind != basetypes.KindFunction {
				continue
			}
			if n.FilePath != filePath {
				continue
			}
			if n.Name != name {
				continue
			}
			return n.ID
		}
		return ""
	}

	// lookupRecvType resolves a receiver-expression name first against
	// the enclosing function's parameter scope, then the file-wide tenv.
	// Per-function scope is needed so calls like `func F(reg *Registry)
	// { reg.Register(...) }` get the right `receiver_type` even when
	// another function in the same file has a parameter or local named
	// `reg` with a different type.
	lookupRecvType := func(callerID, name string) (string, bool) {
		if callerID != "" {
			if scope, ok := paramsByFunc[callerID]; ok {
				if t, ok := scope[name]; ok {
					return t, true
				}
			}
		}
		t, ok := tenv[name]
		return t, ok
	}

	// recvNameByID maps a method node ID to its receiver variable name, so a
	// selector call can be classified as invoked on the method's own receiver
	// (s.counter.Increment() / s.helper()) — the basis for indirect
	// receiver-field-mutation attribution.
	recvNameByID := map[string]string{}
	recvTypeByID := map[string]string{}
	for _, n := range result.Nodes {
		if n.Kind == basetypes.KindMethod && n.Meta != nil {
			if rn, _ := n.Meta["recv_name"].(string); rn != "" {
				recvNameByID[n.ID] = rn
			}
			if rt, _ := n.Meta["receiver"].(string); rt != "" {
				recvTypeByID[n.ID] = rt
			}
		}
	}

	// --- Calls ---
	for _, c := range calls {
		callerID := findEnclosingFunc(funcRanges, c.line)
		if callerID == "" {
			continue
		}
		// gRPC client-stub call: `pkg.New<Service>Client(conn).Method(...)`
		// (inline chain) or `stub.Method(...)` where `stub` came from a
		// `New<Service>Client` constructor. Emitted to a dedicated
		// placeholder that the resolver's ResolveGRPCStubCalls pass lands
		// on the server-side handler method. Intercepted ahead of normal
		// selector handling so the call doesn't resolve onto the generated
		// client-interface method instead of the actual handler.
		if c.isSelector {
			if svc, ok := goGRPCStubService(c, grpcStubVars); ok {
				target := "unresolved::grpc::" + svc + "::" + c.method
				edge := &basetypes.Edge{
					From: callerID, To: target,
					Kind: basetypes.EdgeCalls, FilePath: filePath, Line: c.line,
					Meta: map[string]any{
						"via":          "grpc.stub",
						"grpc_service": svc,
						"grpc_method":  c.method,
					},
				}
				stampReturnUsage(edge, c.returnUsage)
				result.Edges = append(result.Edges, edge)
				emitGoSpawnEdge(c, callerID, target, filePath, result)
				continue
			}
			// Temporal workflow → activity / child-workflow dispatch:
			// `workflow.ExecuteActivity(ctx, X, ...)` etc. Emitted to a
			// dedicated placeholder that the resolver's
			// ResolveTemporalCalls pass lands on the activity / workflow
			// function the worker has registered under that name.
			// Intercepted ahead of normal selector handling so the call
			// doesn't resolve onto the SDK's generic `ExecuteActivity`
			// helper instead of the actual activity body.
			if c.tempKind == "activity" || c.tempKind == "workflow" {
				// Wrapper detection: when the dispatch name is a PARAMETER of
				// the enclosing function, this function is a dispatch wrapper
				// (e.g. executeActivity(ctx, ao, name, …) {
				// workflow.ExecuteActivity(ctx, name, …) }). The parameter is
				// not a real activity name, so the stub could never resolve —
				// suppress the noise and mark the wrapper instead. Propagating
				// a caller's literal/const argument into the dispatch
				// (cross-file wrapper-FOLLOWING) needs call-argument flow and
				// is a deliberate, documented blind spot for now.
				if !c.tempEnvDefault {
					if names, ok := paramNamesByFunc[callerID]; ok {
						if names[c.tempName] {
							markGoTemporalWrapper(result, callerID, c.tempKind, c.tempName)
							// Emit a wrapper-stub edge that the resolver's
							// wrapper-following pass can use as an anchor:
							// from=callerID, target=placeholder,
							// temporal_name_param=paramName. No literal
							// temporal_name resolution here (it's a param);
							// the resolver synthesises a proper stub for each
							// caller that passes a literal at this position.
							target := "unresolved::temporal::" + c.tempKind + "::" + c.tempName
							meta := map[string]any{
								"via":                 "temporal.stub",
								"temporal_kind":       c.tempKind,
								"temporal_name":       c.tempName,
								"temporal_name_param": c.tempName,
							}
							if c.tempLocal {
								meta["temporal_local"] = true
							}
							result.Edges = append(result.Edges, &basetypes.Edge{
								From: callerID, To: target,
								Kind: basetypes.EdgeCalls, FilePath: filePath, Line: c.line,
								Meta: meta,
							})
							continue
						}
					}
				}
				target := "unresolved::temporal::" + c.tempKind + "::" + c.tempName
				meta := map[string]any{
					"via":           "temporal.stub",
					"temporal_kind": c.tempKind,
					"temporal_name": c.tempName,
				}
				if c.tempLocal {
					meta["temporal_local"] = true
				}
				if c.tempEnvDefault {
					meta["temporal_name_origin"] = "env_default"
					if c.tempEnvSource != "" {
						meta["temporal_env_source"] = c.tempEnvSource
					}
					if c.tempDefaultConst != "" {
						meta["temporal_default_const"] = c.tempDefaultConst
					}
				}
				if c.tempVarTrace {
					// Variable-traced dispatch name (Cat 2): the name was the
					// last intra-procedural assignment to a bare local — a
					// best-effort static guess (a later conditional reassign
					// may not execute). The resolver lands it at the
					// speculative tier, and (when the traced value is a const
					// NAME) dereferences it to the literal via the const map.
					meta["temporal_name_origin"] = "var_trace"
				}
				if recvName := recvNameByID[callerID]; recvName != "" {
					if arg := goTemporalDispatchArg(c.callNode); arg != nil && arg.Type() == "selector_expression" {
						op := arg.ChildByFieldName("operand")
						fld := arg.ChildByFieldName("field")
						if op != nil && fld != nil && op.Content(src) == recvName {
							meta["temporal_name_field"] = fld.Content(src)
							if rt := recvTypeByID[callerID]; rt != "" {
								meta["temporal_recv_type"] = rt
							}
						}
					}
				}
				edge := &basetypes.Edge{
					From: callerID, To: target,
					Kind: basetypes.EdgeCalls, FilePath: filePath, Line: c.line,
					Meta: meta,
				}
				stampReturnUsage(edge, c.returnUsage)
				result.Edges = append(result.Edges, edge)
				emitGoSpawnEdge(c, callerID, target, filePath, result)
				continue
			}
		}
		var target string
		if !c.isSelector {
			target = "unresolved::" + c.callName
			edge := &basetypes.Edge{
				From: callerID, To: target,
				Kind: basetypes.EdgeCalls, FilePath: filePath, Line: c.line,
			}
			applyGoGRPCRegisterMeta(edge, c, src, tenv)
			applyGoTemporalRegisterMeta(edge, c)
			applyGoTemporalHandlerMeta(edge, c)
			applyGoTemporalSignalQueryMeta(edge, c)
			applyGoTemporalStartMeta(edge, c)
			stampReturnUsage(edge, c.returnUsage)
			attachGoTemporalCallArgNames(edge, c, c.callNode, src, paramNamesByFunc[callerID])
			result.Edges = append(result.Edges, edge)
			emitGoSpawnEdge(c, callerID, target, filePath, result)
			continue
		}
		if importPath, ok := imports[c.receiver]; ok {
			target = "unresolved::extern::" + importPath + "::" + c.method
			edge := &basetypes.Edge{
				From: callerID, To: target,
				Kind: basetypes.EdgeCalls, FilePath: filePath, Line: c.line,
			}
			applyGoGRPCRegisterMeta(edge, c, src, tenv)
			applyGoTemporalRegisterMeta(edge, c)
			applyGoTemporalHandlerMeta(edge, c)
			applyGoTemporalSignalQueryMeta(edge, c)
			applyGoTemporalStartMeta(edge, c)
			stampReturnUsage(edge, c.returnUsage)
			attachGoTemporalCallArgNames(edge, c, c.callNode, src, paramNamesByFunc[callerID])
			result.Edges = append(result.Edges, edge)
			emitGoSpawnEdge(c, callerID, target, filePath, result)
			continue
		}
		target = "unresolved::*." + c.method
		edge := &basetypes.Edge{
			From: callerID, To: target,
			Kind: basetypes.EdgeCalls, FilePath: filePath, Line: c.line,
		}
		// Classify the call against the enclosing method's own receiver so the
		// capability synthesizer can attribute indirect field mutations:
		//   s.counter.Increment()  → recv_field=counter (mutates s.counter)
		//   s.helper()             → recv_self=true     (mutates s's fields
		//                                                 transitively via helper)
		if recvName := recvNameByID[callerID]; recvName != "" {
			if c.receiver == recvName {
				edge.Meta = map[string]any{"recv_self": true}
			} else if f, ok := ownReceiverField(c.receiver, recvName); ok {
				edge.Meta = map[string]any{"recv_field": f}
			}
		}
		if recvType, ok := lookupRecvType(callerID, c.receiver); ok {
			if edge.Meta == nil {
				edge.Meta = map[string]any{}
			}
			edge.Meta["receiver_type"] = recvType
		} else if strings.Contains(c.receiver, ".") || strings.Contains(c.receiver, "(") {
			// Chain walk needs both the file-wide tenv and the
			// enclosing function's parameter scope as one map. Compose
			// without mutating either.
			composed := tenv
			if scope, ok := paramsByFunc[callerID]; ok && len(scope) > 0 {
				composed = make(typeEnv, len(tenv)+len(scope))
				for k, v := range tenv {
					composed[k] = v
				}
				for k, v := range scope {
					composed[k] = v
				}
			}
			if chainType := resolveChainType(c.receiver, composed, result); chainType != "" {
				if edge.Meta == nil {
					edge.Meta = map[string]any{}
				}
				edge.Meta["receiver_type"] = chainType
			}
		}
		applyGoGRPCRegisterMeta(edge, c, src, tenv)
		applyGoTemporalRegisterMeta(edge, c)
		applyGoTemporalSignalQueryMeta(edge, c)
		applyGoTemporalStartMeta(edge, c)
		stampReturnUsage(edge, c.returnUsage)
		attachGoTemporalCallArgNames(edge, c, c.callNode, src, paramNamesByFunc[callerID])
		result.Edges = append(result.Edges, edge)
		emitGoSpawnEdge(c, callerID, target, filePath, result)
	}

	// --- Observability events ---
	emitGoObservabilityEvents(observabilityEvents,
		func(line int) string { return findEnclosingFunc(funcRanges, line) },
		filePath, result)

	// --- Event pub/sub edges ---
	// Transport resolution needs the file's full import set, which the
	// tree walk above finished collecting, so it runs here in the
	// post-pass alongside the other deferred coverage emitters.
	emitGoPubsubEvents(pubsubCandidates, importPathValues(imports),
		func(line int) string { return findEnclosingFunc(funcRanges, line) },
		filePath, result)

	// --- String observations (metrics, error messages, routes) ---
	emitGoStringEvents(stringEvents,
		func(line int) string { return findEnclosingFunc(funcRanges, line) },
		filePath, result)

	// --- Feature flag checks ---
	emitGoFlagChecks(flagEvents,
		func(line int) string { return findEnclosingFunc(funcRanges, line) },
		filePath, result)

	// --- Config keys (viper) ---
	emitGoConfigKeys(configEvents,
		func(line int) string { return findEnclosingFunc(funcRanges, line) },
		filePath, result)

	// --- SQL queries ---
	// Dialect inference uses the same imports map the call walker
	// already builds. When the file imports a recognised SQL
	// driver, KindTable nodes get db::<dialect>::... IDs; otherwise
	// they fall back to db::generic::...
	emitGoSQLEvents(sqlEvents, inferGoSQLDialect(imports),
		func(line int) string { return findEnclosingFunc(funcRanges, line) },
		filePath, result)

	// --- Composite literals (instantiations) ---
	for _, r := range instantiates {
		callerID := findEnclosingFunc(funcRanges, r.line)
		if callerID == "" {
			callerID = filePath
		}
		result.Edges = append(result.Edges, &basetypes.Edge{
			From: callerID, To: "unresolved::" + r.typeName,
			Kind: r.kind, FilePath: filePath, Line: r.line,
		})
	}

	// --- Type assertions + declaration type references ---
	for _, r := range typeRefs {
		callerID := findEnclosingFunc(funcRanges, r.line)
		if callerID == "" {
			callerID = filePath
		}
		result.Edges = append(result.Edges, &basetypes.Edge{
			From: callerID, To: "unresolved::" + r.typeName,
			Kind: r.kind, FilePath: filePath, Line: r.line,
		})
	}

	// --- Function/method values passed as arguments ---
	// Selector expression in arg position: h.handleHealth
	for _, v := range valueSels {
		callerID := findEnclosingFunc(funcRanges, v.line)
		if callerID == "" {
			callerID = filePath
		}
		edge := &basetypes.Edge{
			From: callerID, To: "unresolved::*." + v.field,
			Kind: v.kind, FilePath: filePath, Line: v.line,
		}
		if recvType, ok := lookupRecvType(callerID, v.receiver); ok {
			edge.Meta = map[string]any{"receiver_type": recvType}
		}
		result.Edges = append(result.Edges, edge)
	}

	// Bare identifier in arg position: paserCalls as a value.
	for _, v := range valueIdents {
		if isGoBuiltinOrKeyword(v.name) {
			continue
		}
		callerID := findEnclosingFunc(funcRanges, v.line)
		if callerID == "" {
			callerID = filePath
		}
		target := "unresolved::" + v.name
		if id := localFuncID(v.name); id != "" {
			target = id
		}
		result.Edges = append(result.Edges, &basetypes.Edge{
			From: callerID, To: target,
			Kind: basetypes.EdgeReads, FilePath: filePath, Line: v.line,
		})
	}

	// Bare identifier as struct field value: &X{RunE: runClean}
	for _, v := range fieldValIdents {
		if isGoBuiltinOrKeyword(v.name) {
			continue
		}
		callerID := findEnclosingFunc(funcRanges, v.line)
		if callerID == "" {
			callerID = filePath
		}
		target := "unresolved::" + v.name
		if id := localFuncID(v.name); id != "" {
			target = id
		}
		result.Edges = append(result.Edges, &basetypes.Edge{
			From: callerID, To: target,
			Kind: basetypes.EdgeReads, FilePath: filePath, Line: v.line,
		})
	}

	// Selector as struct field value: {Handler: h.handleHealth}
	for _, v := range fieldValSels {
		callerID := findEnclosingFunc(funcRanges, v.line)
		if callerID == "" {
			callerID = filePath
		}
		edge := &basetypes.Edge{
			From: callerID, To: "unresolved::*." + v.field,
			Kind: v.kind, FilePath: filePath, Line: v.line,
		}
		if recvType, ok := lookupRecvType(callerID, v.receiver); ok {
			edge.Meta = map[string]any{"receiver_type": recvType}
		}
		result.Edges = append(result.Edges, edge)
	}

	// Temporal step/executor field: `ActivityExecutor{ActivityName: "X"}`.
	// PURPOSE — emits a marker edge so the resolver can join the string
	// literal at the construction site to the dispatch that reads this field.
	// RATIONALE — separate pass because it fires on keyed_element nodes, not
	// call expressions; the construction site and dispatch site may be in
	// different functions or even files.
	// KEYWORDS — temporal, executor-field, marker
	for _, ef := range executorFields {
		callerID := findEnclosingFunc(funcRanges, ef.line)
		if callerID == "" {
			callerID = filePath
		}
		result.Edges = append(result.Edges, &basetypes.Edge{
			From: callerID,
			To:   "unresolved::temporal-executor::" + ef.typeName + "::" + ef.field,
			Kind: basetypes.EdgeCalls, FilePath: filePath, Line: ef.line,
			Meta: map[string]any{
				"via":            "temporal.executor-field",
				"executor_type":  ef.typeName,
				"executor_field": ef.field,
				"executor_value": ef.value,
			},
		})
	}

	// Assignment / inc / dec selector LHS — EdgeWrites from the
	// enclosing function to the assigned field. Same resolution path
	// as the value-side selectors: the resolver lands on the field
	// node when we know the receiver's type, otherwise the edge stays
	// unresolved::*.field for downstream cleanup.
	for _, v := range writes {
		callerID := findEnclosingFunc(funcRanges, v.line)
		if callerID == "" {
			callerID = filePath
		}
		edge := &basetypes.Edge{
			From: callerID, To: "unresolved::*." + v.field,
			Kind: v.kind, FilePath: filePath, Line: v.line,
		}
		if recvType, ok := lookupRecvType(callerID, v.receiver); ok {
			edge.Meta = map[string]any{"receiver_type": recvType}
		}
		result.Edges = append(result.Edges, edge)
	}

	// ORM TableName() override resolution. detectGoORMModel uses gorm's
	// snake_case+plural naming convention, but gorm honours an explicit
	// `func (T) TableName() string { return "..." }` override. The
	// override method emits as a separate KindMethod node, so this
	// post-pass runs after every node in the file has been emitted and
	// rewires any convention-derived EdgeModelsTable to the literal.
	rewireORMTableNameOverrides(root, src, result)

	// WebSocket upgrade handlers → real-time endpoint edges.
	emitGoWebSocketEdges(src, filePath, result)

	// Same-file constant/variable value references → impact-radius reads.
	captureValueRefCandidates(result, root, filePath, src)
	captureFnValueCandidates(result, root, filePath, src)

	// Gin middleware-chain dispatcher + route registrations → resolver hints.
	mineGinMiddleware(src, result)

	return result, nil
}
