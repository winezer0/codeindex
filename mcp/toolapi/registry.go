// Package toolapi exposes codeindex MCP tools through a transport-neutral registry.
package toolapi

import (
	"context"
	"encoding/json"
	"errors"
	toolscontract "github.com/winezer0/codeindex/tools/contract"
	"sort"
	"time"
)

var (
	// ErrNilService 表示工具注册表缺少查询服务。
	ErrNilService = errors.New("nil mcp service")
	// ErrUnknownTool 表示请求的工具名未注册。
	ErrUnknownTool = errors.New("unknown tool")
	// ErrInvalidRequest 表示工具入参 JSON 无法解析。
	ErrInvalidRequest = errors.New("invalid request")
)

// Handler 是 transport-neutral 的工具调用函数。
type Handler func(context.Context, json.RawMessage) (any, error)

// Tool 描述一个可被 HTTP 或 MCP transport 暴露的查询工具。
type Tool struct {
	Name          string
	Description   string
	InputSchema   map[string]any
	Handler       Handler
	backend       string
	executionPath string
}

// ToolInfo 是对外列举工具时返回的稳定元数据。
type ToolInfo struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

// Registry 保存工具名到查询实现的映射。
type Registry struct {
	tools       map[string]Tool
	metrics     *performanceMetrics
	environment toolscontract.QueryEnvironment
}

// NewRegistry 基于查询服务创建默认工具注册表。
//
// 入参：
//   - service：只读查询服务。
//
// 返回值：
//   - *Registry：包含 P0 查询能力的工具注册表。
//   - error：service 为空时返回 ErrNilService。
func NewRegistry(ctx context.Context, service toolscontract.QueryService) (*Registry, error) {
	if service == nil {
		return nil, ErrNilService
	}
	environment, err := service.Environment(ctx)
	if err != nil {
		return nil, err
	}
	reg := &Registry{
		tools:       make(map[string]Tool),
		metrics:     newPerformanceMetrics(),
		environment: environment,
	}
	reg.registerDefaults(service)
	reg.registerPerformanceReport()
	return reg, nil
}

// List 返回按名称排序的工具元数据。
//
// 返回值：
//   - []ToolInfo：稳定排序后的工具列表。
func (r *Registry) List() []ToolInfo {
	if r == nil {
		return nil
	}
	out := make([]ToolInfo, 0, len(r.tools))
	for _, tool := range r.tools {
		out = append(out, ToolInfo{
			Name:        tool.Name,
			Description: tool.Description,
			InputSchema: tool.InputSchema,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Name < out[j].Name
	})
	return out
}

// Call 根据工具名和 JSON 入参执行一次工具调用。
//
// 入参：
//   - name：工具名称。
//   - payload：JSON 入参，空内容按 `{}` 处理。
//
// 返回值：
//   - any：工具调用结果。
//   - error：未知工具、入参错误或业务查询错误。
func (r *Registry) Call(name string, payload json.RawMessage) (any, error) {
	return r.CallContext(context.Background(), name, payload)
}

// CallContext invokes one registered tool with the caller context.
func (r *Registry) CallContext(ctx context.Context, name string, payload json.RawMessage) (any, error) {
	if r == nil {
		return nil, ErrUnknownTool
	}
	tool, ok := r.tools[name]
	if !ok {
		return nil, ErrUnknownTool
	}
	if name == "query_performance_report" {
		return tool.Handler(ctx, payload)
	}
	started := time.Now()
	result, err := tool.Handler(ctx, payload)
	nodes, edges, reason := resultScanStats(result)
	r.metrics.record(tool, invocationMetric{
		duration: time.Since(started), scannedNodes: nodes, scannedEdges: edges,
		error: err != nil, reason: reason,
	})
	return result, err
}
func (r *Registry) register(tool Tool) {
	tool.backend = r.environment.Backend
	tool.executionPath = executionPath(tool.Name, r.environment.Capabilities)
	r.tools[tool.Name] = tool
}
func (r *Registry) registerPerformanceReport() {
	r.register(Tool{
		Name:        "query_performance_report",
		Description: "Report bounded aggregate query costs without arguments or source data.",
		InputSchema: objectSchema(nil, nil),
		Handler: func(ctx context.Context, payload json.RawMessage) (any, error) {
			if err := decode(payload, &struct{}{}); err != nil {
				return nil, err
			}
			return r.metrics.report(), nil
		},
	})
}
func executionPath(toolName string, capabilities map[string]bool) string {
	capabilityByTool := map[string]string{
		"search_symbols":       toolscontract.CapabilitySymbolSearch,
		"search_code":          toolscontract.CapabilitySymbolSearch,
		"get_file_summary":     toolscontract.CapabilityFileSubgraph,
		"dead_code_candidates": toolscontract.CapabilityDeadCodeCandidates,
		"risk_hotspots":        toolscontract.CapabilityNodeFanCounts,
	}
	capability := capabilityByTool[toolName]
	if capability == "" {
		return "direct"
	}
	if capabilities[capability] {
		return "fast_path"
	}
	return "fallback"
}
func (r *Registry) registerDefaults(service toolscontract.QueryService) {
	r.register(Tool{
		Name:        "codeindex_status",
		Description: "Report graph database health, counts, repositories, and available query capabilities.",
		InputSchema: objectSchema(nil, nil),
		Handler: func(ctx context.Context, payload json.RawMessage) (any, error) {
			if err := decode(payload, &struct{}{}); err != nil {
				return nil, err
			}
			return service.CodeindexStatus(ctx)
		},
	})
	r.register(Tool{
		Name:        "search_symbols",
		Description: "Search code symbols by name, qualified name, ID, or fuzzy text.",
		InputSchema: objectSchema(map[string]any{
			"query":        stringSchema("Symbol name, qualified name, ID, or fuzzy query text."),
			"limit":        integerSchema("Maximum number of results."),
			"repo_prefix":  stringSchema("Optional canonical repository prefix filter."),
			"workspace_id": stringSchema("Optional workspace identity filter."),
			"project_id":   stringSchema("Optional repository-relative project identity; root is '.'."),
			"scope_id":     stringSchema("Optional complete code-scope identity filter."),
			"package":      stringSchema("Optional exact package/module name filter."),
			"language":     stringSchema("Optional programming language filter."),
			"kinds":        stringArraySchema("Optional node kind filters."),
		}, []string{"query"}),
		Handler: wrapContext(service.SearchSymbols),
	})
	r.register(Tool{
		Name:        "search_code",
		Description: "Search code with graph context, identifier expansion, full-text recall, and stable ranking.",
		InputSchema: objectSchema(map[string]any{
			"query":        stringSchema("Audit intent, symbol name, qualified name, ID, or code keyword."),
			"limit":        integerSchema("Maximum number of ranked results."),
			"repo_prefix":  stringSchema("Optional canonical repository prefix filter."),
			"workspace_id": stringSchema("Optional workspace identity filter."),
			"project_id":   stringSchema("Optional repository-relative project identity; root is '.'."),
			"scope_id":     stringSchema("Optional complete code-scope identity filter."),
			"package":      stringSchema("Optional exact package/module name filter."),
			"language":     stringSchema("Optional programming language filter."),
			"kinds":        stringArraySchema("Optional node kind filters."),
		}, []string{"query"}),
		Handler: wrapContext(service.SearchCode),
	})
	r.register(Tool{
		Name:        "grep_code",
		Description: "Search raw repository files, comments, configuration, and other text with a bounded regular expression.",
		InputSchema: objectSchema(map[string]any{
			"pattern":          stringSchema("Regular expression to search in repository text."),
			"path":             stringSchema("Optional repository-relative directory or file path."),
			"glob":             stringSchema("Optional file-name glob filter."),
			"case_insensitive": booleanSchema("Enable case-insensitive matching."),
			"max_results":      integerSchema("Maximum number of matches."),
		}, []string{"pattern"}),
		Handler: wrapContext(service.GrepCode),
	})
	r.register(Tool{
		Name:        "file_read",
		Description: "Read bounded source file content within the configured repository root.",
		InputSchema: objectSchema(map[string]any{
			"file_path":     stringSchema("Repository-relative source file path."),
			"offset":        integerSchema("Start line number."),
			"limit":         integerSchema("Maximum number of lines."),
			"allowed_paths": stringArraySchema("Optional frozen repository-relative file paths."),
		}, []string{"file_path"}),
		Handler: wrapContext(service.ReadFile),
	})
	r.register(Tool{
		Name:        "code_snippet",
		Description: "Read a bounded source range with surrounding context.",
		InputSchema: objectSchema(map[string]any{
			"file_path":     stringSchema("Repository-relative source file path."),
			"start_line":    integerSchema("First target line."),
			"end_line":      integerSchema("Last target line."),
			"context":       integerSchema("Context lines before and after the target."),
			"allowed_paths": stringArraySchema("Optional frozen repository-relative file paths."),
		}, []string{"file_path", "start_line"}),
		Handler: wrapContext(service.CodeSnippet),
	})
	r.register(Tool{
		Name:        "file_list",
		Description: "List bounded repository entries matching an optional pattern.",
		InputSchema: objectSchema(map[string]any{
			"path":          stringSchema("Repository-relative directory path."),
			"pattern":       stringSchema("Optional file-name glob pattern."),
			"limit":         integerSchema("Maximum number of entries."),
			"allowed_paths": stringArraySchema("Optional frozen repository-relative paths."),
		}, nil),
		Handler: wrapContext(service.ListFiles),
	})
	r.register(Tool{
		Name:        "file_glob",
		Description: "List bounded repository entries matching a glob pattern.",
		InputSchema: objectSchema(map[string]any{
			"path":          stringSchema("Repository-relative directory path."),
			"pattern":       stringSchema("File-name glob pattern."),
			"limit":         integerSchema("Maximum number of entries."),
			"allowed_paths": stringArraySchema("Optional frozen repository-relative paths."),
		}, nil),
		Handler: wrapContext(service.GlobFiles),
	})
	r.register(Tool{
		Name:        "graph_query",
		Description: "Query the code graph for symbols, call relationships, and bounded data-flow paths.",
		InputSchema: objectSchema(withScopeFilter(map[string]any{
			"query_type": stringSchema("resolve_node, find_callers, find_callees, or find_taint_paths."),
			"symbol":     stringSchema("Symbol name or qualified name."),
			"target":     stringSchema("Target symbol for data-flow paths."),
			"depth":      integerSchema("Maximum traversal depth."),
		}), []string{"query_type", "symbol"}),
		Handler: wrapContext(service.GraphQuery),
	})
	r.register(Tool{
		Name:        "get_audit_context",
		Description: "Aggregate bounded symbol, file, call, impact, and entrypoint evidence for audit navigation.",
		InputSchema: objectSchema(withScopeFilter(map[string]any{
			"entry": stringSchema("Optional entry point or symbol query."), "symbol": stringSchema("Optional symbol query."),
			"file_path": stringSchema("Optional repository-relative file path."), "max_depth": integerSchema("Maximum traversal depth."),
			"limit": integerSchema("Maximum results per section."), "scan_budget": integerSchema("Maximum graph edges scanned."),
			"include_dataflow": map[string]any{"type": "boolean", "description": "Include local data-flow evidence."},
		}), nil),
		Handler: wrapContext(service.GetAuditContext),
	})
	r.register(Tool{
		Name:        "find_reachable_sinks",
		Description: "Find caller-specified sink patterns reachable by calls from an entry symbol.",
		InputSchema: objectSchema(withScopeFilter(map[string]any{
			"entry": stringSchema("Entry symbol query."), "sink_patterns": stringArraySchema("Sink names, IDs, qualified names, or glob patterns."),
			"max_depth": integerSchema("Maximum call traversal depth."), "limit": integerSchema("Maximum sinks."), "scan_budget": integerSchema("Maximum graph edges scanned."),
		}), []string{"entry", "sink_patterns"}),
		Handler: wrapContext(service.FindReachableSinks),
	})
	r.register(Tool{
		Name:        "find_source_to_sink_candidates",
		Description: "Find static data-flow candidates from caller-specified source and sink patterns without built-in security rules.",
		InputSchema: objectSchema(withScopeFilter(map[string]any{
			"source_patterns": stringArraySchema("Source names, IDs, qualified names, or glob patterns."), "sink_patterns": stringArraySchema("Sink names, IDs, qualified names, or glob patterns."),
			"repo_prefix": stringSchema("Optional repository prefix filter."), "language": stringSchema("Optional language filter."),
			"max_depth": integerSchema("Maximum data-flow traversal depth."), "limit": integerSchema("Maximum candidate pairs."), "candidate_limit": integerSchema("Maximum source or sink candidates per pattern set."), "scan_budget": integerSchema("Maximum graph nodes and edges scanned."), "min_tier": stringSchema("Minimum accepted confidence tier."),
		}), []string{"source_patterns", "sink_patterns"}),
		Handler: wrapContext(service.FindSourceToSinkCandidates),
	})
	r.register(Tool{
		Name:        "get_symbol_context",
		Description: "Return a symbol definition with adjacent edges, callers, callees, and data-flow evidence.",
		InputSchema: objectSchema(withScopeFilter(map[string]any{
			"id":         stringSchema("Exact node ID."),
			"query":      stringSchema("Symbol ID, qualified name, or fuzzy name."),
			"max_edges":  integerSchema("Maximum adjacent edges."),
			"edge_kinds": stringArraySchema("Optional edge kind filters."),
		}), nil),
		Handler: wrapContext(service.GetSymbolContext),
	})
	r.register(Tool{
		Name:        "get_file_summary",
		Description: "Summarize symbols, imports, calls, and data flow for one file.",
		InputSchema: objectSchema(withScopeFilter(map[string]any{
			"file_path":   stringSchema("Repository-relative file path."),
			"limit":       integerSchema("Maximum results per summary section."),
			"scan_budget": integerSchema("Maximum number of scanned edges."),
		}), []string{"file_path"}),
		Handler: wrapContext(service.GetFileSummary),
	})
	r.register(Tool{
		Name:        "find_callers",
		Description: "Find bounded callers for a target symbol.",
		InputSchema: callQuerySchema(),
		Handler:     wrapContext(service.FindCallers),
	})
	r.register(Tool{
		Name:        "find_callees",
		Description: "Find bounded callees for a target symbol.",
		InputSchema: callQuerySchema(),
		Handler:     wrapContext(service.FindCallees),
	})
	r.register(Tool{
		Name:        "trace_call_path",
		Description: "Trace bounded call paths between two symbols.",
		InputSchema: objectSchema(withScopeFilter(map[string]any{
			"source":                 stringSchema("Source symbol query."),
			"target":                 stringSchema("Target symbol query."),
			"edge_kinds":             stringArraySchema("Allowed path edge kinds."),
			"include_routes":         booleanSchema("Include query-time route projection edges."),
			"include_dispatch":       booleanSchema("Include query-time dispatch projection edges; enabled by default when omitted."),
			"min_tier":               stringSchema("Minimum accepted confidence tier."),
			"include_evidence_edges": booleanSchema("Include filtered relation edges in gaps."),
			"max_depth":              integerSchema("Maximum call graph traversal depth."),
			"limit":                  integerSchema("Maximum number of paths."),
			"scan_budget":            integerSchema("Maximum number of inspected adjacency edges."),
		}), []string{"source", "target"}),
		Handler: wrapContext(service.TraceCallPath),
	})
	r.register(Tool{
		Name:        "flow_between",
		Description: "Find data-flow paths between source and sink node IDs.",
		InputSchema: objectSchema(withScopeFilter(map[string]any{
			"source_id":   stringSchema("Source node ID."),
			"sink_id":     stringSchema("Sink node ID."),
			"max_depth":   integerSchema("Maximum data-flow traversal depth."),
			"limit":       integerSchema("Maximum number of paths."),
			"scan_budget": integerSchema("Maximum number of scanned edges."),
			"min_tier":    stringSchema("Minimum accepted confidence tier."),
		}), []string{"source_id", "sink_id"}),
		Handler: wrapContext(service.FlowBetween),
	})
	r.register(Tool{
		Name:        "find_dataflow_paths",
		Description: "Find bounded data-flow paths from source node IDs to target node IDs.",
		InputSchema: objectSchema(withScopeFilter(map[string]any{
			"source_ids":  stringArraySchema("Source node IDs."),
			"target_ids":  stringArraySchema("Target node IDs."),
			"max_depth":   integerSchema("Maximum data-flow traversal depth."),
			"limit":       integerSchema("Maximum number of paths."),
			"scan_budget": integerSchema("Maximum number of scanned edges."),
			"min_tier":    stringSchema("Minimum accepted confidence tier."),
		}), []string{"source_ids", "target_ids"}),
		Handler: wrapContext(service.FindDataflowPaths),
	})
	r.register(Tool{
		Name:        "find_entrypoints",
		Description: "Find framework, runtime, and Go main code entry points.",
		InputSchema: objectSchema(withScopeFilter(map[string]any{
			"repo_prefix":   stringSchema("Optional repository prefix filter."),
			"include_tests": map[string]any{"type": "boolean", "description": "Include test entry points."},
			"limit":         integerSchema("Maximum number of results."),
			"scan_budget":   integerSchema("Maximum graph nodes scanned."),
		}), nil),
		Handler: wrapContext(service.FindEntrypoints),
	})
	r.register(Tool{
		Name:        "dead_code_candidates",
		Description: "Find functions and methods without incoming call references.",
		InputSchema: objectSchema(withScopeFilter(map[string]any{
			"repo_prefix":   stringSchema("Optional repository prefix filter."),
			"include_tests": map[string]any{"type": "boolean", "description": "Include test code candidates."},
			"limit":         integerSchema("Maximum number of results."),
		}), nil),
		Handler: wrapContext(service.DeadCodeCandidates),
	})
	r.register(Tool{Name: "risk_hotspots", Description: "Rank function and method audit priorities with explainable factors.", InputSchema: objectSchema(withScopeFilter(map[string]any{
		"file":            stringSchema("Optional repository-relative source file filter."),
		"node_kind":       stringSchema("Optional graph node kind filter."),
		"entrypoint_only": booleanSchema("Return only nodes reachable from an entry point."),
		"limit":           integerSchema("Maximum number of results."),
		"page":            integerSchema("One-based result page."),
		"page_size":       integerSchema("Number of results per page."),
	}), nil), Handler: wrapContext(service.RiskHotspots)})
	r.register(Tool{Name: "dependency_impact", Description: "Find bounded reverse dependency impact paths.", InputSchema: objectSchema(withScopeFilter(map[string]any{"target": stringSchema("Target node ID or symbol query."), "max_depth": integerSchema("Maximum reverse traversal depth."), "limit": integerSchema("Maximum affected nodes."), "scan_budget": integerSchema("Maximum scanned edges.")}), []string{"target"}), Handler: wrapContext(service.DependencyImpact)})
	r.register(Tool{Name: "explain_node_edges", Description: "Explain a node's adjacent graph edges and evidence.", InputSchema: objectSchema(withScopeFilter(map[string]any{"id": stringSchema("Exact node ID."), "query": stringSchema("Node query."), "max_edges": integerSchema("Maximum evidence edges per edge type.")}), nil), Handler: wrapContext(service.ExplainNodeEdges)})
}
