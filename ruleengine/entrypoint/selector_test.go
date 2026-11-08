package entrypoint

import (
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestSelectorIdentity covers canonical contracts, configuration namespaces and diagnostic near matches.
func TestSelectorIdentity(t *testing.T) {
	for _, test := range []struct {
		selector string
		node     toolscontract.NodeInfo
		match    bool
		text     string
		kinds    []basetypes.NodeKind
	}{
		{"GET", toolscontract.NodeInfo{Name: "http::GET::/users", Kind: basetypes.KindContract}, true, "http::GET::", []basetypes.NodeKind{basetypes.KindContract}},
		{"TRACE", toolscontract.NodeInfo{Name: "http::TRACE::/users", Kind: basetypes.KindContract}, true, "http::TRACE::", []basetypes.NodeKind{basetypes.KindContract}},
		{"/users/:id", toolscontract.NodeInfo{Name: "http::GET::/users/{p1}", Kind: basetypes.KindContract}, true, "/users/{p1}", []basetypes.NodeKind{basetypes.KindContract}},
		{"/users", toolscontract.NodeInfo{Name: "grpc::GET::/users", Kind: basetypes.KindContract}, false, "/users", []basetypes.NodeKind{basetypes.KindContract}},
		{"env::TOKEN", toolscontract.NodeInfo{Name: "TOKEN", Ecosys: "ENV", Kind: basetypes.KindConfigKey}, true, "TOKEN", []basetypes.NodeKind{basetypes.KindConfigKey, basetypes.KindContract}},
		{"cfg::env::TOKEN", toolscontract.NodeInfo{ID: "cfg::env::TOKEN", Name: "TOKEN", Kind: basetypes.KindConfigKey}, true, "TOKEN", []basetypes.NodeKind{basetypes.KindConfigKey}},
		{"cfg::env::TOKEN", toolscontract.NodeInfo{ID: "cfg::env::OTHER", Name: "TOKEN", Kind: basetypes.KindConfigKey}, false, "TOKEN", []basetypes.NodeKind{basetypes.KindConfigKey}},
		{"topic::jobs", toolscontract.NodeInfo{QualName: "topic::jobs::worker", Kind: basetypes.KindContract}, true, "topic::jobs", []basetypes.NodeKind{basetypes.KindContract}},
		{"topic::jobs", toolscontract.NodeInfo{Name: "topic::jobs-extra", Kind: basetypes.KindContract}, false, "topic::jobs", []basetypes.NodeKind{basetypes.KindContract}},
		{"topic::jobs", toolscontract.NodeInfo{Name: "topic::jobs", Kind: basetypes.KindFunction}, false, "topic::jobs", []basetypes.NodeKind{basetypes.KindContract}},
		{"topic::jobs", toolscontract.NodeInfo{Name: "jobs", Kind: basetypes.KindConfigKey}, false, "topic::jobs", []basetypes.NodeKind{basetypes.KindContract}},
	} {
		t.Run(test.selector+test.node.Name+string(test.node.Kind), func(t *testing.T) {
			if !IsSelector(test.selector) || MatchesSelector(test.node, test.selector) != test.match {
				t.Fatalf("identity=%+v", test)
			}
			query := CompileCatalogRequest(Request{Selector: test.selector})
			if query.Text != test.text || !reflect.DeepEqual(query.Kinds, test.kinds) {
				t.Fatalf("query=%#v", query)
			}
		})
	}
	for _, selector := range []string{"Read", "", "post"} {
		if IsSelector(selector) {
			t.Fatalf("ordinary name accepted: %q", selector)
		}
	}
	if configKey("key") != "key" || configKey("cfg::env") != "env" {
		t.Fatal("configuration key extraction changed")
	}
	for _, prefix := range []string{viperPrefix, flagsPrefix, mapPrefix, secretPrefix, tagPrefix} {
		if !isConfigSelector(prefix + "key") {
			t.Fatalf("configuration namespace lost: %q", prefix)
		}
	}
	if !reflect.DeepEqual(RelationKinds(toolscontract.NodeInfo{Kind: basetypes.KindConfigKey}), []basetypes.EdgeKind{basetypes.EdgeReadsConfig, basetypes.EdgeReadsEnv, basetypes.EdgeUsesEnv}) || !reflect.DeepEqual(RelationKinds(toolscontract.NodeInfo{Name: "topic::jobs"}), []basetypes.EdgeKind{basetypes.EdgeConsumes, basetypes.EdgeProvides}) {
		t.Fatal("external relation ownership changed")
	}
}
