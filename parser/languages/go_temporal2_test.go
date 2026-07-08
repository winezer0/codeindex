package languages

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/parser/basetypes"
)

// --- In-workflow handler declarations (query / signal / update) -----
//
// These mirror the Java SDK's @QueryMethod / @SignalMethod /
// @UpdateMethod annotations: from inside a workflow body the Go SDK
// declares the named query / signal / update channels the workflow
// serves. We surface each as a `via=temporal.handler` EdgeCalls edge
// carrying temporal_kind + temporal_name so the graph records, per
// workflow, the named handlers it exposes — symmetric with the Java
// side's per-method annotation edges.

func TestGoTemporal_SetQueryHandler(t *testing.T) {
	fix := runGoExtract(t, `package wf

import "go.temporal.io/sdk/workflow"

func OrderWorkflow(ctx workflow.Context) error {
	workflow.SetQueryHandler(ctx, "status", func() (string, error) { return "ok", nil })
	return nil
}
`)
	edges := temporalEdgesByVia(fix, "temporal.handler")
	require.Len(t, edges, 1)
	e := edges[0]
	assert.Equal(t, "query", e.Meta["temporal_kind"])
	assert.Equal(t, "status", e.Meta["temporal_name"])
	assert.Equal(t, "pkg/foo.go::OrderWorkflow", e.From,
		"handler edge must originate from the enclosing workflow function")
}

func TestGoTemporal_GetSignalChannel(t *testing.T) {
	fix := runGoExtract(t, `package wf

import "go.temporal.io/sdk/workflow"

func OrderWorkflow(ctx workflow.Context) error {
	ch := workflow.GetSignalChannel(ctx, "cancel")
	_ = ch
	return nil
}
`)
	edges := temporalEdgesByVia(fix, "temporal.handler")
	require.Len(t, edges, 1)
	assert.Equal(t, "signal", edges[0].Meta["temporal_kind"])
	assert.Equal(t, "cancel", edges[0].Meta["temporal_name"])
}

func TestGoTemporal_SetUpdateHandler(t *testing.T) {
	fix := runGoExtract(t, `package wf

import "go.temporal.io/sdk/workflow"

func OrderWorkflow(ctx workflow.Context) error {
	workflow.SetUpdateHandler(ctx, "retry", func() error { return nil })
	return nil
}
`)
	edges := temporalEdgesByVia(fix, "temporal.handler")
	require.Len(t, edges, 1)
	assert.Equal(t, "update", edges[0].Meta["temporal_kind"])
	assert.Equal(t, "retry", edges[0].Meta["temporal_name"])
}

func TestGoTemporal_SetUpdateHandlerWithOptions(t *testing.T) {
	fix := runGoExtract(t, `package wf

import "go.temporal.io/sdk/workflow"

func OrderWorkflow(ctx workflow.Context) error {
	workflow.SetUpdateHandlerWithOptions(ctx, "retry", func() error { return nil }, workflow.UpdateHandlerOptions{})
	return nil
}
`)
	edges := temporalEdgesByVia(fix, "temporal.handler")
	require.Len(t, edges, 1)
	assert.Equal(t, "update", edges[0].Meta["temporal_kind"])
	assert.Equal(t, "retry", edges[0].Meta["temporal_name"])
}

func TestGoTemporal_SetQueryHandlerWithOptions(t *testing.T) {
	fix := runGoExtract(t, `package wf

import "go.temporal.io/sdk/workflow"

func OrderWorkflow(ctx workflow.Context) error {
	workflow.SetQueryHandlerWithOptions(ctx, "status", func() (string, error) { return "ok", nil }, workflow.QueryHandlerOptions{})
	return nil
}
`)
	edges := temporalEdgesByVia(fix, "temporal.handler")
	require.Len(t, edges, 1)
	assert.Equal(t, "query", edges[0].Meta["temporal_kind"])
	assert.Equal(t, "status", edges[0].Meta["temporal_name"])
}

func TestGoTemporal_GetSignalChannelWithOptions(t *testing.T) {
	fix := runGoExtract(t, `package wf

import "go.temporal.io/sdk/workflow"

func OrderWorkflow(ctx workflow.Context) error {
	ch := workflow.GetSignalChannelWithOptions(ctx, "cancel", workflow.SignalChannelOptions{})
	_ = ch
	return nil
}
`)
	edges := temporalEdgesByVia(fix, "temporal.handler")
	require.Len(t, edges, 1)
	assert.Equal(t, "signal", edges[0].Meta["temporal_kind"])
	assert.Equal(t, "cancel", edges[0].Meta["temporal_name"])
}

func TestGoTemporal_HandlerNonLiteralNameUndetected(t *testing.T) {
	// Query / signal / update names are matched by string at runtime;
	// a non-literal name (variable / selector) can't be pinned here, so
	// no handler edge is emitted — high-precision, no guessing.
	fix := runGoExtract(t, `package wf

import "go.temporal.io/sdk/workflow"

func OrderWorkflow(ctx workflow.Context, q string) error {
	workflow.SetQueryHandler(ctx, q, func() (string, error) { return "ok", nil })
	return nil
}
`)
	assert.Empty(t, temporalEdgesByVia(fix, "temporal.handler"),
		"non-literal handler name must not be detected")
}

func TestGoTemporal_HandlerAliasedImportDetected(t *testing.T) {
	// Consistent with the dispatch detector: an aliased workflow import is
	// canonicalised and the handler declaration is detected.
	fix := runGoExtract(t, `package wf

import wf "go.temporal.io/sdk/workflow"

func OrderWorkflow(ctx wf.Context) error {
	wf.SetQueryHandler(ctx, "status", func() (string, error) { return "ok", nil })
	return nil
}
`)
	edges := temporalEdgesByVia(fix, "temporal.handler")
	require.Len(t, edges, 1)
	assert.Equal(t, "query", edges[0].Meta["temporal_kind"])
	assert.Equal(t, "status", edges[0].Meta["temporal_name"])
}

// --- Outbound signal sends / query calls ----------------------------
//
// A workflow (or a service holding a Temporal client) can signal or
// query an ALREADY-RUNNING workflow by name. These are the consumer
// side of the signal/query namespaces — distinct from the in-workflow
// handler declarations. We surface them as EdgeCalls edges tagged
// `via=temporal.signal-send` / `temporal.query-call` carrying the
// signal/query name (the 4th positional argument, a string literal).
//
// APIs (the name is always the 4th positional arg, after ctx +
// workflowID + runID):
//
//	workflow.SignalExternalWorkflow(ctx, wid, rid, "name", arg)   // workflow -> workflow
//	client.SignalWorkflow(ctx, wid, rid, "name", arg)            // service  -> workflow
//	client.QueryWorkflow(ctx, wid, rid, "name", args...)         // service  -> workflow
//
// (Note: there is no workflow.QueryWorkflow — querying is a client-side
// operation; and SignalExternalWorkflow already returns a Future, so
// there is no ...Async variant.)

func TestGoTemporal_SignalExternalWorkflow(t *testing.T) {
	fix := runGoExtract(t, `package wf

import "go.temporal.io/sdk/workflow"

func Orchestrator(ctx workflow.Context) error {
	return workflow.SignalExternalWorkflow(ctx, "order-123", "", "cancel-request", nil).Get(ctx, nil)
}
`)
	edges := temporalEdgesByVia(fix, "temporal.signal-send")
	require.Len(t, edges, 1)
	assert.Equal(t, "signal", edges[0].Meta["temporal_kind"])
	assert.Equal(t, "cancel-request", edges[0].Meta["temporal_name"])
}

func TestGoTemporal_ClientSignalWorkflow(t *testing.T) {
	// Receiver is an arbitrary client variable, so detection is by
	// method name (like the Register* helpers), gated on a string-literal
	// name in the 4th position.
	fix := runGoExtract(t, `package svc

func Cancel(c Client) error {
	return c.SignalWorkflow(ctx, "order-123", "", "cancel-request", nil)
}
`)
	edges := temporalEdgesByVia(fix, "temporal.signal-send")
	require.Len(t, edges, 1)
	assert.Equal(t, "signal", edges[0].Meta["temporal_kind"])
	assert.Equal(t, "cancel-request", edges[0].Meta["temporal_name"])
}

func TestGoTemporal_ClientQueryWorkflow(t *testing.T) {
	fix := runGoExtract(t, `package svc

func Status(c Client) {
	c.QueryWorkflow(ctx, "order-123", "", "get-status")
}
`)
	edges := temporalEdgesByVia(fix, "temporal.query-call")
	require.Len(t, edges, 1)
	assert.Equal(t, "query", edges[0].Meta["temporal_kind"])
	assert.Equal(t, "get-status", edges[0].Meta["temporal_name"])
}

func TestGoTemporal_OutboundNonLiteralNameUndetected(t *testing.T) {
	// Signal/query names are matched by string at runtime; a non-literal
	// name can't be pinned, so no outbound edge is emitted.
	fix := runGoExtract(t, `package svc

func Cancel(c Client, name string) error {
	return c.SignalWorkflow(ctx, "order-123", "", name, nil)
}
`)
	assert.Empty(t, temporalEdgesByVia(fix, "temporal.signal-send"))
}

func TestGoTemporal_SignalExternalAliasedDetected(t *testing.T) {
	// SignalExternalWorkflow is a workflow-package function; an aliased
	// import is canonicalised to the "workflow" receiver and detected.
	fix := runGoExtract(t, `package wf

import wf "go.temporal.io/sdk/workflow"

func Orchestrator(ctx wf.Context) error {
	return wf.SignalExternalWorkflow(ctx, "order-123", "", "cancel-request", nil).Get(ctx, nil)
}
`)
	edges := temporalEdgesByVia(fix, "temporal.signal-send")
	require.Len(t, edges, 1)
	assert.Equal(t, "signal", edges[0].Meta["temporal_kind"])
	assert.Equal(t, "cancel-request", edges[0].Meta["temporal_name"])
}

// --- Service-side workflow START (ExecuteWorkflow / SignalWithStartWorkflow) ---

func TestGoTemporal_ExecuteWorkflowStart(t *testing.T) {
	// client.ExecuteWorkflow(ctx, opts, WorkflowFn, args...) — workflow is
	// the 3rd positional arg, reduced from the func reference.
	fix := runGoExtract(t, `package svc

func Start(c Client) {
	c.ExecuteWorkflow(ctx, opts, OrderWorkflow, 1)
}
`)
	edges := temporalEdgesByVia(fix, "temporal.start")
	require.Len(t, edges, 1)
	assert.Equal(t, "workflow", edges[0].Meta["temporal_kind"])
	assert.Equal(t, "OrderWorkflow", edges[0].Meta["temporal_name"])
}

func TestGoTemporal_SignalWithStartWorkflow(t *testing.T) {
	// client.SignalWithStartWorkflow(ctx, wfID, sig, arg, opts, workflow, ...)
	// — the workflow is the 6th positional arg.
	fix := runGoExtract(t, `package svc

func Start(c Client) {
	c.SignalWithStartWorkflow(ctx, "order-1", "cancel", nil, opts, OrderWorkflow, 1)
}
`)
	edges := temporalEdgesByVia(fix, "temporal.start")
	require.Len(t, edges, 1)
	assert.Equal(t, "workflow", edges[0].Meta["temporal_kind"])
	assert.Equal(t, "OrderWorkflow", edges[0].Meta["temporal_name"])
}

// --- Dispatch wrapper detection (issue #80 Q2) ----------------------
//
// A function that forwards one of its parameters as the dispatch name is
// a wrapper; the parameter is not a real activity name, so emitting a stub
// for it is noise. We suppress the stub and mark the function as a wrapper
// (temporal_wrapper_*) for a future interprocedural follower. Propagating
// the caller's argument through the wrapper (cross-file) is not yet done.

func TestGoTemporal_WrapperParamDispatchSuppressed(t *testing.T) {
	fix := runGoExtract(t, `package wf

import "go.temporal.io/sdk/workflow"

func executeActivity(ctx workflow.Context, name string, args ...any) error {
	return workflow.ExecuteActivity(ctx, name, args...).Get(ctx, nil)
}
`)
	// PR2: the parameter-forwarded dispatch now emits a wrapper-anchor stub
	// carrying temporal_name_param (instead of being fully suppressed). The
	// resolver's wrapper-following pass uses this anchor to synthesise real
	// stubs at callers that pass a literal activity name.
	stubs := temporalEdgesByVia(fix, "temporal.stub")
	require.Len(t, stubs, 1, "wrapper must emit exactly one anchor temporal.stub edge")
	assert.Equal(t, "name", stubs[0].Meta["temporal_name_param"],
		"wrapper anchor stub must carry temporal_name_param")

	// The wrapper function is marked for the interprocedural follower.
	var wrapper *basetypes.Node
	for _, n := range fix.nodesByKind[basetypes.KindFunction] {
		if n.Name == "executeActivity" {
			wrapper = n
		}
	}
	require.NotNil(t, wrapper)
	assert.Equal(t, "activity", wrapper.Meta["temporal_wrapper_kind"])
	assert.Equal(t, "name", wrapper.Meta["temporal_wrapper_param"])
}

func TestGoTemporal_WrapperEmitsParamStub(t *testing.T) {
	// A wrapper function that forwards its `name` param as the dispatch name
	// must emit a temporal.stub edge with temporal_name_param="name".
	fix := runGoExtract(t, `package wf

import "go.temporal.io/sdk/workflow"

func execAct(ctx workflow.Context, name string, in any) workflow.Future {
    return workflow.ExecuteActivity(ctx, name, in)
}
`)
	stubs := temporalEdgesByVia(fix, "temporal.stub")
	require.Len(t, stubs, 1, "wrapper must emit exactly one temporal.stub edge")
	e := stubs[0]
	assert.Equal(t, "activity", e.Meta["temporal_kind"])
	assert.Equal(t, "name", e.Meta["temporal_name_param"],
		"wrapper stub must carry temporal_name_param")
}

func TestGoTemporal_CallerEdgeHasArgNames(t *testing.T) {
	// A call to a wrapper-like function with a string-literal argument
	// must carry arg_names on the call edge.
	fix := runGoExtract(t, `package wf

import "go.temporal.io/sdk/workflow"

func execAct(ctx workflow.Context, name string, in any) workflow.Future {
    return workflow.ExecuteActivity(ctx, name, in)
}

func OrderWorkflow(ctx workflow.Context, id string) error {
    execAct(ctx, "ChargeCard", id)
    return nil
}
`)
	// Find the call edge from OrderWorkflow to execAct
	var callerEdge *basetypes.Edge
	for _, e := range fix.edgesByKind[basetypes.EdgeCalls] {
		if e.Meta != nil {
			if names, ok := e.Meta["arg_names"]; ok {
				_ = names
				callerEdge = e
				break
			}
		}
	}
	require.NotNil(t, callerEdge, "call edge to execAct must carry arg_names")
	argNames, ok := callerEdge.Meta["arg_names"].([]string)
	require.True(t, ok, "arg_names must be []string")
	// Position 1 (0-indexed) should be "ChargeCard"
	require.Greater(t, len(argNames), 1)
	assert.Equal(t, "ChargeCard", argNames[1])
}

func TestGoTemporal_ExecutorFieldDispatch_EmitsStubMeta(t *testing.T) {
	// The dispatch `e.ActivityName` on a receiver of type ActivityExecutor
	// must carry temporal_name_field + temporal_recv_type on the stub edge.
	fix := runGoExtract(t, `package wf

import "go.temporal.io/sdk/workflow"

type ActivityExecutor struct{ ActivityName string }

func (e ActivityExecutor) Run(ctx workflow.Context) {
    workflow.ExecuteActivity(ctx, e.ActivityName)
}
`)
	stubs := temporalEdgesByVia(fix, "temporal.stub")
	require.Len(t, stubs, 1)
	s := stubs[0]
	assert.Equal(t, "ActivityName", s.Meta["temporal_name_field"])
	assert.Equal(t, "ActivityExecutor", s.Meta["temporal_recv_type"])

	// Construction site: ActivityExecutor{ActivityName: "ChargeCard"}
	// should emit a temporal.executor-field marker edge.
	fix2 := runGoExtract(t, `package wf

func setup() {
    _ = ActivityExecutor{ActivityName: "ChargeCard"}
}
`)
	markers := temporalEdgesByVia(fix2, "temporal.executor-field")
	require.Len(t, markers, 1)
	m := markers[0]
	assert.Equal(t, "ActivityExecutor", m.Meta["executor_type"])
	assert.Equal(t, "ActivityName", m.Meta["executor_field"])
	assert.Equal(t, "ChargeCard", m.Meta["executor_value"])
}

func TestGoTemporal_FuncReturningConstant_EmitsConstValue(t *testing.T) {
	// PURPOSE — a func that returns a single string literal must emit a
	// ConstValue entry (not just a KindFunction node) so the resolver's
	// const-deref map can map the func name to its literal value.
	ext := NewGoExtractor()
	result, err := ext.Extract("pkg/foo.go", []byte(`package foo

func GetChargeActivityName() string { return "ChargeActivity" }
`))
	require.NoError(t, err)

	// Find the function node
	var funcNode *basetypes.Node
	for _, n := range result.Nodes {
		if n.Kind == basetypes.KindFunction && n.Name == "GetChargeActivityName" {
			funcNode = n
			break
		}
	}
	require.NotNil(t, funcNode, "KindFunction node GetChargeActivityName must exist")

	// Find the ConstValue for it
	var cv *basetypes.ConstValue
	for i := range result.ConstValues {
		if result.ConstValues[i].NodeID == funcNode.ID {
			cv = &result.ConstValues[i]
			break
		}
	}
	require.NotNil(t, cv, "ConstValue for GetChargeActivityName must be emitted")
	assert.Equal(t, "ChargeActivity", cv.Value)
	assert.Equal(t, "pkg/foo.go", cv.FilePath)
}

func TestGoTemporal_ExecuteActivity_CallExprName(t *testing.T) {
	// PURPOSE — workflow.ExecuteActivity(ctx, GetX()) must emit a temporal.stub
	// edge with temporal_name == "GetX" so the resolver can deref the func name
	// to its return literal via the const-deref map.
	fix := runGoExtract(t, `package wf

import "go.temporal.io/sdk/workflow"

func WF(ctx workflow.Context) {
	workflow.ExecuteActivity(ctx, GetX())
}
`)
	edges := temporalEdgesByVia(fix, "temporal.stub")
	require.Len(t, edges, 1)
	e := edges[0]
	assert.Equal(t, "GetX", e.Meta["temporal_name"])
	assert.Equal(t, "activity", e.Meta["temporal_kind"])
	assert.Equal(t, "unresolved::temporal::activity::GetX", e.To)
}

func TestGoTemporal_ExecuteActivity_PackageCallExprName(t *testing.T) {
	fix := runGoExtract(t, `package wf

import (
	"go.temporal.io/sdk/workflow"
	"example.com/constants"
)

func WF(ctx workflow.Context) {
	workflow.ExecuteActivity(ctx, constants.GetChargeActivityName())
}
`)
	edges := temporalEdgesByVia(fix, "temporal.stub")
	require.Len(t, edges, 1)
	assert.Equal(t, "GetChargeActivityName", edges[0].Meta["temporal_name"])
}
