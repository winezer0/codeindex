package queryserv

import (
	"encoding/json"
	"testing"

	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestParameterProjection preserves declaration slots from memory and JSON-shaped metadata.
func TestParameterProjection(t *testing.T) {
	for _, test := range []struct {
		name     string
		position any
		want     int
	}{
		{"memory", 2, 2}, {"int64", int64(2), 2}, {"JSON", float64(2), 2}, {"unknown", nil, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			node := &basetypes.Node{ID: "formal", Kind: basetypes.KindParam, Name: "value", Meta: map[string]any{basetypes.MetaPosition: test.position, basetypes.MetaParameterKind: basetypes.ParameterKeywordOnly, basetypes.MetaVariadic: true, basetypes.MetaParameterSourceName: "$value"}}
			projected := nodeInfo(node)
			data, err := json.Marshal(projected)
			if err != nil {
				t.Fatal(err)
			}
			var replay toolscontract.NodeInfo
			if err := json.Unmarshal(data, &replay); err != nil {
				t.Fatal(err)
			}
			if replay.ParameterPosition != test.want || replay.ParameterKind != basetypes.ParameterKeywordOnly || !replay.Variadic || replay.Name != "value" || replay.ParameterSourceName != "$value" {
				t.Fatalf("lost declaration identity: %+v", replay)
			}
		})
	}
}
