package resolver

import (
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// TemporalOrphan 命名 Temporal 契约中在图内没有对应方的一侧。
type TemporalOrphan struct {
	From string `json:"from"`           // the dispatching / sending node
	Kind string `json:"kind"`           // activity / workflow / signal / query
	Name string `json:"name"`           // the dispatched / signalled / queried name
	File string `json:"file,omitempty"` // call-site file, when known
	Line int    `json:"line,omitempty"`
}

// TemporalOrphanReport 是 DetectTemporalOrphans 的结果。每个列表是 Temporal 调用
// 图中一种不同的完整性缺口。
type TemporalOrphanReport struct {
	// BrokenDispatch: a workflow dispatches an activity / child workflow
	// whose name resolves to nothing (the temporal.stub edge is still a
	// placeholder). Almost always an error — a broken or renamed call.
	BrokenDispatch []TemporalOrphan `json:"broken_dispatch"`
	// SignalNoHandler / QueryNoHandler: a signal is sent / a query is
	// called with a name no workflow handles. An error (sending into the
	// void).
	SignalNoHandler []TemporalOrphan `json:"signal_no_handler"`
	QueryNoHandler  []TemporalOrphan `json:"query_no_handler"`
	// OrphanActivity / OrphanWorkflow: a registered activity / workflow
	// nobody dispatches or starts. A warning — dead code or unfinished.
	OrphanActivity []string `json:"orphan_activity"`
	OrphanWorkflow []string `json:"orphan_workflow"`
}

// DetectTemporalOrphans 遍历已解析的 Temporal 图并报告上述四种完整性缺口。只读。
func DetectTemporalOrphans(g graph_store.Store) TemporalOrphanReport {
	var rep TemporalOrphanReport
	if g == nil {
		return rep
	}

	// Signal/query handler name sets (providers).
	signalHandled := map[string]bool{}
	queryHandled := map[string]bool{}
	// Activities/workflows that have at least one resolved inbound
	// dispatch (consumed).
	consumed := map[string]bool{}

	for e := range g.EdgesByKind(basetypes.EdgeCalls) {
		if e == nil || e.Meta == nil {
			continue
		}
		via, _ := e.Meta[basetypes.MetaVia].(string)
		kind, _ := e.Meta[basetypes.MetaTemporalKind].(string)
		name, _ := e.Meta[basetypes.MetaTemporalName].(string)
		switch via {
		case "temporal.handler":
			switch kind {
			case "signal":
				signalHandled[name] = true
			case "query":
				queryHandled[name] = true
			}
		case basetypes.ViaTemporalStub:
			if strings.HasPrefix(e.To, temporalStubPrefix) {
				// P0: a dispatch whose call site is a test file is almost
				// always a fixture/mock (handler is a stub or lives in
				// another repo); counting it as a broken_dispatch is the
				// dominant false positive. Skip it — keyed on the edge's
				// own FilePath (the dispatcher), so it's robust under both
				// full and incremental reindex (no Node.Meta dependency).
				if isTestFilePath(e.SourceFile) {
					continue
				}
				rep.BrokenDispatch = append(rep.BrokenDispatch, TemporalOrphan{
					From: e.From, Kind: kind, Name: name, File: e.SourceFile, Line: e.Line,
				})
			} else if e.To != "" {
				consumed[e.To] = true
			}
		}
	}

	// Second pass for senders/callers now that the handler sets are known.
	for e := range g.EdgesByKind(basetypes.EdgeCalls) {
		if e == nil || e.Meta == nil {
			continue
		}
		via, _ := e.Meta[basetypes.MetaVia].(string)
		name, _ := e.Meta[basetypes.MetaTemporalName].(string)
		switch via {
		case basetypes.ViaTemporalSignalSend:
			if name != "" && !signalHandled[name] {
				rep.SignalNoHandler = append(rep.SignalNoHandler, TemporalOrphan{
					From: e.From, Kind: "signal", Name: name, File: e.SourceFile, Line: e.Line,
				})
			}
		case basetypes.ViaTemporalQueryCall:
			if name != "" && !queryHandled[name] {
				rep.QueryNoHandler = append(rep.QueryNoHandler, TemporalOrphan{
					From: e.From, Kind: "query", Name: name, File: e.SourceFile, Line: e.Line,
				})
			}
		}
	}

	// Registered-but-unconsumed activities / workflows. Only Go nodes
	// carry temporal_role from a worker.Register* call; an activity with
	// no resolved inbound dispatch is dead.
	checkOrphanRole := func(n *basetypes.Node) {
		if n == nil || n.Language != "go" {
			return
		}
		role, _ := n.Meta["temporal_role"].(string)
		switch role {
		case "activity":
			if !consumed[n.ID] {
				rep.OrphanActivity = append(rep.OrphanActivity, n.ID)
			}
		case "workflow":
			if !consumed[n.ID] {
				rep.OrphanWorkflow = append(rep.OrphanWorkflow, n.ID)
			}
		}
	}
	for n := range g.NodesByKind(basetypes.KindFunction) {
		checkOrphanRole(n)
	}
	for n := range g.NodesByKind(basetypes.KindMethod) {
		checkOrphanRole(n)
	}
	return rep
}
