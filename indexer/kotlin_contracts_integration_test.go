package indexer_test

import (
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestIndexKotlinGenericAndSpringContracts checks the persisted parser facts.
func TestIndexKotlinGenericAndSpringContracts(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "kotlin-contracts", DefaultConfig())
	var generic, arity, params, returnType, route, ktorRoute, entity, injection, selfWrite int
	var mutableFieldID, counterFieldID, flowFieldID, flowParamID, flowLocalID, flowMethodID string
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil {
			continue
		}
		if node.Kind == basetypes.KindGenericParam && node.Name == "T" {
			if node.Meta[basetypes.MetaBound] != "Number" || node.StartLine != 18 {
				t.Fatalf("generic bound = %#v", node.Meta)
			}
			generic++
		}
		if node.Kind == basetypes.KindFunction && node.Name == "variadic" {
			if node.ArgCount == nil || node.ArgCount.String() != "1..*" {
				t.Fatalf("persisted vararg arity = %#v", node.ArgCount)
			}
			arity++
		}
		if node.Kind == basetypes.KindFunction && node.Name == "consume" {
			got, _ := node.Meta[basetypes.MetaParams].([]string)
			if len(got) != 2 || got[0] != "items" || got[1] != "flag" {
				t.Fatalf("persisted parameter names = %#v", node.Meta[basetypes.MetaParams])
			}
			params++
		}
		if node.Kind == basetypes.KindFunction && node.Name == "wrap" {
			if got := node.Meta[basetypes.MetaReturnType]; got != "(Int) -> String" {
				t.Fatalf("persisted return type = %#v", got)
			}
			returnType++
		}
		if node.Kind == basetypes.KindEvent && node.Meta[basetypes.MetaFramework] == basetypes.FrameworkSpring {
			contract := node.Meta[basetypes.MetaContractID]
			if contract != "http::GET::/users" && contract != "http::POST::/explicit" && contract != "http::GET::/items" && contract != "http::POST::/items" &&
				contract != "http::GET::/spring-first" && contract != "http::GET::/spring-second" ||
				contract == "http::GET::/users" && node.StartLine != 5 ||
				contract == "http::POST::/explicit" && node.StartLine != 11 ||
				(contract == "http::GET::/items" || contract == "http::POST::/items") && node.StartLine != 45 ||
				(contract == "http::GET::/spring-first" || contract == "http::GET::/spring-second") && node.StartLine != 3 {
				t.Fatalf("unexpected spring contract: %#v", node.Meta)
			}
			route++
		}
		if node.Kind == basetypes.KindEvent && node.Meta[basetypes.MetaFramework] == basetypes.FrameworkKtor {
			contract := node.Meta[basetypes.MetaContractID]
			if contract != "http::GET::/ktor/users" && contract != "http::GET::/ktor-first" && contract != "http::POST::/ktor-second" ||
				contract == "http::GET::/ktor/users" && node.StartLine != 34 ||
				(contract == "http::GET::/ktor-first" || contract == "http::POST::/ktor-second") && node.StartLine != 3 {
				t.Fatalf("unexpected Ktor contract: %#v", node.Meta)
			}
			ktorRoute++
		}
		if node.Kind == basetypes.KindType && node.Name == "DynamicTable" {
			if node.Meta[basetypes.MetaTableName] != "DynamicTable" {
				t.Fatalf("dynamic table evidence = %#v", node.Meta)
			}
			entity++
		}
		if node.Kind == basetypes.KindField && node.Name == "x" && node.Meta[basetypes.MetaReceiver] == "Mutable" {
			mutableFieldID = node.ID
		}
		if node.Kind == basetypes.KindField && node.Name == "count" && node.Meta[basetypes.MetaReceiver] == "Counter" {
			counterFieldID = node.ID
		}
		if node.Kind == basetypes.KindField && node.Name == "x" && node.Meta[basetypes.MetaReceiver] == "FlowBox" {
			flowFieldID = node.ID
		}
		if node.Kind == basetypes.KindMethod && node.Name == "move" && node.Meta[basetypes.MetaReceiver] == "FlowBox" {
			flowMethodID = node.ID
		}
		if node.Kind == basetypes.KindParam && node.Name == "v" {
			flowParamID = node.ID
		}
		if node.Kind == basetypes.KindLocal && node.Name == "saved" {
			flowLocalID = node.ID
		}
	}
	if flowFieldID == "" || flowParamID == "" || flowLocalID == "" || flowMethodID == "" {
		t.Fatalf("missing FlowBox graph IDs: field=%q param=%q local=%q method=%q", flowFieldID, flowParamID, flowLocalID, flowMethodID)
	}
	var flowWrite, flowRead, paramToField, fieldToLocal int
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge != nil && edge.Kind == basetypes.EdgeConsumes && edge.Meta[basetypes.MetaDIToken] == "Repo" {
			if edge.Line != 30 {
				t.Errorf("injection line = %d, want 30", edge.Line)
			}
			injection++
		}
		if edge != nil && edge.Kind == basetypes.EdgeWrites && edge.To == mutableFieldID && mutableFieldID != "" {
			selfWrite++
		}
		if edge != nil && edge.Kind == basetypes.EdgeWrites && edge.To == counterFieldID && counterFieldID != "" {
			selfWrite++
		}
		if edge == nil {
			continue
		}
		if edge.From == flowMethodID && edge.To == flowFieldID && edge.Kind == basetypes.EdgeWrites {
			flowWrite++
		}
		if edge.From == flowMethodID && edge.To == flowFieldID && edge.Kind == basetypes.EdgeReads {
			flowRead++
		}
		if edge.From == flowParamID && edge.To == flowFieldID && edge.Kind == basetypes.EdgeValueFlow {
			paramToField++
		}
		if edge.From == flowFieldID && edge.To == flowLocalID && edge.Kind == basetypes.EdgeValueFlow {
			fieldToLocal++
		}
	}
	if generic != 1 || arity != 1 || params != 1 || returnType != 1 || route != 6 || ktorRoute != 3 || entity != 1 || injection != 1 || selfWrite != 2 {
		t.Fatalf("generic=%d, arity=%d, params=%d, return=%d, spring=%d, ktor=%d, entity=%d, injection=%d, self_write=%d; want 1/1/1/1/6/3/1/1/2", generic, arity, params, returnType, route, ktorRoute, entity, injection, selfWrite)
	}
	if flowWrite != 1 || flowRead != 1 || paramToField != 1 || fieldToLocal != 1 {
		t.Fatalf("FlowBox write/read/param-to-field/field-to-local = %d/%d/%d/%d; want 1/1/1/1", flowWrite, flowRead, paramToField, fieldToLocal)
	}
}
