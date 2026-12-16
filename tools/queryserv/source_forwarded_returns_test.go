package queryserv

import (
	"fmt"
	"strings"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// TestSourceOperationsForwardedReturns preserves real forwarding and receiving slots through the production query.
func TestSourceOperationsForwardedReturns(t *testing.T) {
	root, err := testfixture.Path("others/ast-binding")
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewServiceWithRoot(graph_memory.New(), root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := service.CloseSourceOperations(); err != nil {
			t.Error(err)
		}
	})
	const file = "forwarded_returns.go"
	result, err := service.SourceOperations(t.Context(), toolscontract.SourceOperationsRequest{FilePath: file, AllowedPaths: []string{file}})
	if err != nil || len(result.Gaps) != 0 {
		t.Fatalf("forwarding query gaps=%v error=%v", result.Gaps, err)
	}
	var forwarded, receivers []string
	sameLineCallColumns := make(map[string]int)
	for _, operation := range result.Operations {
		for _, value := range operation.ForwardedReturns {
			forwarded = append(forwarded, fmt.Sprintf("%s:%d", value.Call.Text, value.ResultCount))
			if len(operation.Returns) != 0 || len(operation.TransparentReturns) != 0 {
				t.Fatal("forwarded call also occupies a scalar return slot")
			}
			if string(operation.Text[value.Call.StartByte-operation.StartByte:value.Call.EndByte-operation.StartByte]) != value.Call.Text {
				t.Fatal("forwarding query changed original call bytes")
			}
		}
		for _, value := range operation.Results {
			if value.Call.Text == "ForwardedTwice()" {
				receivers = append(receivers, fmt.Sprintf("%s:%d:%t", value.Target.Text, value.ReturnPosition, value.Ignored))
				switch value.Target.Text {
				case "firstA", "secondA", "firstB", "secondB":
					sameLineCallColumns[value.Target.Text] = value.Call.StartCol
				}
			}
		}
	}
	if got := strings.Join(forwarded, "\n"); got != "ForwardedPair():2\nForwardedOnce():2" {
		t.Fatalf("forwarded declarations=%q", got)
	}
	if got := strings.Join(receivers, "\n"); got != "first:0:false\nsecond:1:false\n_:0:true\nsecond:1:false\nfirstA:0:false\nsecondA:1:false\nfirstB:0:false\nsecondB:1:false" {
		t.Fatalf("receiving slots=%q", got)
	}
	if sameLineCallColumns["firstA"] != sameLineCallColumns["secondA"] || sameLineCallColumns["firstB"] != sameLineCallColumns["secondB"] || sameLineCallColumns["firstA"] == sameLineCallColumns["firstB"] {
		t.Fatalf("same-line result receivers lost call occurrence columns: %v", sameLineCallColumns)
	}
}
