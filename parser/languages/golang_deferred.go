package languages

import (
	"github.com/winezer0/codeindex/parser/basetypes"
	sitter "github.com/winezer0/codeindex/parser/tsitter"
)

// --- Deferred match buffers ----------------------------------------

type goDeferredCall struct {
	callName   string // plain call
	method     string // selector call method name
	receiver   string // selector call receiver text
	line       int    // 1-based line of call_expression
	isSelector bool
	spawn      bool // call is launched via `go` — emit EdgeSpawns alongside EdgeCalls
	// returnUsage is how the call site consumes the return value
	// (basetypes.ReturnUsage* label), classified from the call node's
	// parent chain at capture time and stamped as edge Meta on every
	// EdgeCalls emitted for this site. Empty when unclassifiable.
	returnUsage string
	// gRPC server registration. Set when this call is the generated
	// `Register<Service>Server(registrar, impl)` helper: grpcRegService
	// is the service name and grpcRegArgNode is the second-argument AST
	// node naming the impl. The impl type itself is resolved in the
	// post-pass below — after the file-wide type environment is fully
	// populated, since the impl may be a variable declared anywhere in
	// the file. Stamped as edge Meta so the resolver's
	// ResolveGRPCStubCalls pass can join client-stub calls to the
	// server-side handler method.
	grpcRegService string
	grpcRegArgNode *sitter.Node
	// Temporal SDK call attribution. tempKind is "" for non-Temporal
	// calls; "activity" / "workflow" / "register_activity" /
	// "register_workflow" identifies which Temporal pattern this call
	// is. tempName is the activity / workflow name extracted from the
	// call (function reference or string literal). tempLocal flags
	// `workflow.ExecuteLocalActivity`. The actual edge target +
	// `via=temporal.stub` / `via=temporal.register` meta is stamped
	// in the call post-pass below; the resolver's ResolveTemporalCalls
	// pass joins stub calls to the registered handler.
	tempKind  string
	tempName  string
	tempLocal bool
	// tempEnvDefault is set when tempName was resolved from a bare
	// variable read from an env var with a literal default (e.g.
	// `cmp.Or(os.Getenv("K"), "Default")`). The stub edge is then tagged
	// `temporal_name_origin=env_default` so the resolver lands it at the
	// speculative tier — the runtime env value may differ from the default.
	tempEnvDefault bool
	// tempVarTrace is set when tempName was recovered by tracing a bare
	// local dispatch variable to its last intra-procedural assignment — a
	// string literal, a const reference, or a no-arg const-returning func
	// (the "meta_vars" broken-dispatch category). The stub edge is tagged
	// `temporal_name_origin=var_trace` so the resolver lands it at the
	// speculative tier — last-assignment-wins is a best-effort static guess.
	tempVarTrace bool
	// tempHandlerKind is "query" / "signal" / "update" when this call
	// is a `workflow.SetQueryHandler` / `GetSignalChannel` /
	// `SetUpdateHandler` in-workflow handler declaration; tempName then
	// carries the handler's string name. `via=temporal.handler` meta is
	// stamped on the emitted edge in the call post-pass below.
	tempHandlerKind string
	// tempDefaultConst is set when the env-default's default argument was a
	// constant REFERENCE (`config.ACTIVITY_NAME_DEFAULT` / a bare const name)
	// rather than a string literal. temporal_name then stays the dispatch
	// variable name; the resolver substitutes the constant's literal value
	// from its const-deref index. Emitted as `temporal_default_const`.
	tempDefaultConst string
	// tempEnvSource records HOW the env-default name was recognised:
	// "os_getenv" (provable os.Getenv / os.LookupEnv read), "allowlist" (a
	// helper name in the configured env-helper allow-list), or "heuristic"
	// (a generic env-named helper matched structurally). Emitted as
	// `temporal_env_source` so the resolver can tier the edge: allow-list /
	// os.Getenv land at the inferred tier, the heuristic stays speculative.
	tempEnvSource string
	// tempOutKind is "signal" / "query" when this call is an outbound
	// signal-send / query-call against a running workflow
	// (SignalExternalWorkflow / SignalWorkflow / QueryWorkflow); tempName
	// then carries the signal/query name. `via=temporal.signal-send` /
	// `temporal.query-call` meta is stamped on the emitted edge below.
	tempOutKind string
	// tempRegisteredName is the canonical registered name when a
	// RegisterActivityWithOptions / RegisterWorkflowWithOptions call
	// overrides it via RegisterOptions{Name: "..."}. tempName still holds
	// the function-reference identifier (used to locate the node); this
	// is the name the activity/workflow is dispatched under and becomes
	// the resolver's index key. Empty when no Name override is present.
	tempRegisteredName string
	// tempRegisterPlural marks a `w.RegisterActivities(&MyActivities{})`
	// struct registration: tempName then holds the struct TYPE name and
	// the resolver promotes every exported method of that struct to a
	// temporal activity keyed by the method name.
	tempRegisterPlural bool
	// tempStartName is the workflow name when this call STARTS a workflow
	// (client.ExecuteWorkflow / SignalWithStartWorkflow). `via=temporal.start`
	// meta is stamped on the emitted edge and the resolver rewrites it to
	// the registered workflow — the "who starts this workflow" edge.
	tempStartName string
	// callNode is the call_expression AST node, retained so the general
	// call-edge emission can extract positional arg names
	// (attachGoTemporalCallArgNames) for the resolver's wrapper-following
	// pass; the executor-field resolver also uses it to inspect the
	// dispatch argument shape (e.g. `e.ActivityName` as a selector).
	// Nil for synthetic / non-call entries.
	callNode *sitter.Node
}

// PURPOSE — captures a struct-literal field assignment to a string literal
// so the Temporal executor-field resolver can join the construction site
// to a dispatch method that reads the same field.
// RATIONALE — separate from goDeferredCall because it fires on composite
// literals, not call expressions; the two passes share a single tree walk.
// KEYWORDS — temporal, executor, struct-field
type goExecutorField struct {
	typeName string
	field    string
	value    string
	line     int
}

type goDeferredTypeRef struct {
	typeName string
	pkg      string // optional qualifier
	line     int
	kind     basetypes.EdgeKind
}

type goDeferredValueSel struct {
	field    string
	receiver string
	line     int
	kind     basetypes.EdgeKind
}

type goDeferredValueIdent struct {
	name string
	line int
}
