package toolscontract

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestTransientTraversalDirection survives transport and detached flow evidence copies.
func TestTransientTraversalDirection(t *testing.T) {
	for _, direction := range []FlowDirection{"", FlowDirectionForward, FlowDirectionReverse} {
		t.Run(string(direction), func(t *testing.T) {
			want := GraphPath{Edges: []EdgeInfo{{From: "contract", To: "handler", Kind: basetypes.EdgeProvides, TraversalDirection: direction}}}
			data, err := json.Marshal(CloneGraphPath(want))
			if err != nil {
				t.Fatal(err)
			}
			var got GraphPath
			if err := json.Unmarshal(data, &got); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("transported traversal = %#v; want %#v", got, want)
			}
		})
	}
}

// TestFlowCopiesDetachMutableEvidence checks every mutable flow contract field.
func TestFlowCopiesDetachMutableEvidence(t *testing.T) {
	bound := 3
	node := NodeInfo{ArgCount: &basetypes.ArityRange{Min: 1, Max: &bound},
		Meta:         map[string]any{"values": []string{"original"}},
		AccessScopes: []basetypes.AccessScopeFact{{Root: "original", Grants: []basetypes.AccessGrant{{}}}}}
	candidate := []basetypes.CandidateEvidence{{CandidateID: "target", Supports: []basetypes.CandidateSupport{{Reason: "original"}}}}
	edge := EdgeInfo{Vias: []string{"via"}, CandidateNodeIDs: []string{"target"}, CandidateEvidence: candidate, Meta: map[string]any{"index": 1, "values": []string{"original"}}}
	path := GraphPath{NodeIDs: []string{"source", "target"}, Edges: []EdgeInfo{edge}, Explanations: []string{"original"}, LowerBound: &bound}
	potential := PotentialPath{PrefixNodes: []string{"source"}, PrefixEdges: []EdgeInfo{edge}, BoundaryEdge: &edge, CandidateEvidence: candidate}
	gap := Gap{Diagnostic: &basetypes.StageDiagnostic{Message: "original"}, PrefixNodeIDs: []string{"source"}, Vias: []string{"via"}, EvidenceEdges: []EdgeInfo{edge}, CandidateNodeIDs: []string{"target"}, CandidateEvidence: candidate, BoundaryEdge: &edge, LowerBound: &bound}
	pair := FlowPairResult{PathIDs: []string{"path"}, GapIDs: []string{"gap"}, BoundaryIDs: []string{"boundary"}}
	for name, makeCopy := range map[string]func() (any, any){
		"node":      func() (any, any) { return CloneNodeInfo(node), CloneNodeInfo(node) },
		"edge":      func() (any, any) { return CloneEdgeInfo(edge), CloneEdgeInfo(edge) },
		"path":      func() (any, any) { return CloneGraphPath(path), CloneGraphPath(path) },
		"potential": func() (any, any) { return ClonePotentialPath(potential), ClonePotentialPath(potential) },
		"gap":       func() (any, any) { return CloneFlowGap(gap), CloneFlowGap(gap) },
		"pair":      func() (any, any) { return CloneFlowPair(pair), CloneFlowPair(pair) },
	} {
		t.Run(name, func(t *testing.T) {
			want, changed := makeCopy()
			mutateFlowCopy(reflect.ValueOf(changed))
			got, _ := makeCopy()
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("copy mutation changed original: got=%+v want=%+v", got, want)
			}
			if reflect.DeepEqual(changed, want) {
				t.Fatal("test did not mutate copied evidence")
			}
		})
	}
	if got := CloneGraphPath(GraphPath{}); !reflect.DeepEqual(got, GraphPath{}) {
		t.Fatalf("nil shape changed: %+v", got)
	}
	if got := CloneNodeInfo(NodeInfo{}); !reflect.DeepEqual(got, NodeInfo{}) {
		t.Fatalf("nil node shape changed: %+v", got)
	}
	if got := CloneEdgeInfo(EdgeInfo{}); !reflect.DeepEqual(got, EdgeInfo{}) {
		t.Fatalf("nil edge shape changed: %+v", got)
	}
	if got := ClonePotentialPath(PotentialPath{}); !reflect.DeepEqual(got, PotentialPath{}) {
		t.Fatalf("nil shape changed: %+v", got)
	}
	if got := CloneFlowGap(Gap{}); !reflect.DeepEqual(got, Gap{}) {
		t.Fatalf("nil shape changed: %+v", got)
	}
	if got := CloneFlowPair(FlowPairResult{}); !reflect.DeepEqual(got, FlowPairResult{}) {
		t.Fatalf("nil shape changed: %+v", got)
	}
}

// mutateFlowCopy changes every writable leaf reached through exported mutable containers.
func mutateFlowCopy(value reflect.Value) {
	switch value.Kind() {
	case reflect.Pointer, reflect.Interface:
		if !value.IsNil() {
			mutateFlowCopy(value.Elem())
		}
	case reflect.Struct:
		for index := 0; index < value.NumField(); index++ {
			mutateFlowCopy(value.Field(index))
		}
	case reflect.Slice:
		for index := 0; index < value.Len(); index++ {
			mutateFlowCopy(value.Index(index))
		}
	case reflect.Map:
		for _, key := range value.MapKeys() {
			mutateFlowCopy(value.MapIndex(key))
		}
	case reflect.String:
		if value.CanSet() {
			value.SetString("mutated")
		}
	case reflect.Int:
		if value.CanSet() {
			value.SetInt(99)
		}
	}
}
