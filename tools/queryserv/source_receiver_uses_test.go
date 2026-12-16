package queryserv

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestSourceOperationsReceiverUses keeps actual instance identities distinct from formal parameters.
func TestSourceOperationsReceiverUses(t *testing.T) {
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
	for _, test := range []struct {
		file, receiver string
		wantUses       []string
	}{
		{file: "ReceiverJava.java", receiver: "this"}, {file: "ReceiverCSharp.cs", receiver: "this"},
		{file: "receiver.php", receiver: "$this"}, {file: "Receiver.kt", receiver: "this"},
		{file: "receiver.cpp", receiver: "this"},
		{file: "receiver.js", receiver: "this", wantUses: []string{"this:42:46:2:19"}},
		{file: "receiver.ts", receiver: "this", wantUses: []string{"this:42:46:2:19"}},
	} {
		t.Run(test.file, func(t *testing.T) {
			if test.wantUses != nil {
				source, err := os.ReadFile(filepath.Join(root, test.file))
				if err != nil {
					t.Fatal(err)
				}
				// The first use remains at line 2, column 19; its byte offset follows the actual newline bytes.
				lineEnd := strings.IndexByte(string(source), '\n')
				start := lineEnd + 1 + 18
				test.wantUses = []string{fmt.Sprintf("this:%d:%d:2:19", start, start+len(test.receiver))}
				if string(source[start:start+len(test.receiver)]) != test.receiver {
					t.Fatal("fixture receiver moved from the expected source position")
				}
			}
			result, err := service.SourceOperations(t.Context(), toolscontract.SourceOperationsRequest{FilePath: test.file, AllowedPaths: []string{test.file}})
			if err != nil || len(result.Gaps) != 0 {
				t.Fatalf("gaps=%v error=%v", result.Gaps, err)
			}
			use, call := false, false
			gotUses := make([]string, 0)
			for _, operation := range result.Operations {
				for _, receiver := range operation.ReceiverUses {
					use = use || receiver.Text == test.receiver
					if test.wantUses != nil {
						gotUses = append(gotUses, fmt.Sprintf("%s:%d:%d:%d:%d", receiver.Type, receiver.StartByte, receiver.EndByte, receiver.StartLine, receiver.StartCol))
					}
				}
				for _, invocation := range operation.Calls {
					call = call || invocation.Receiver.Text == "value" || invocation.Receiver.Text == "$value"
				}
			}
			if !use || !call {
				t.Fatalf("receiver use=%v actual call=%v", use, call)
			}
			if test.wantUses != nil {
				slices.Sort(gotUses)
				if !slices.Equal(gotUses, test.wantUses) {
					t.Fatalf("receiver facts=%v want %v", gotUses, test.wantUses)
				}
			}
		})
	}
}

// TestSourceOperationsDecompositionGaps exposes missing executable relations through the existing query.
func TestSourceOperationsDecompositionGaps(t *testing.T) {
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
	for _, test := range []struct{ file, gap string }{{"decomposition.kt", basetypes.SourceGapComponentCalls}, {"decomposition.cpp", basetypes.SourceGapStructuredBinding}} {
		result, err := service.SourceOperations(t.Context(), toolscontract.SourceOperationsRequest{FilePath: test.file, AllowedPaths: []string{test.file}})
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, operation := range result.Operations {
			found = found || slices.Contains(operation.BindingGaps, test.gap)
		}
		if !found {
			t.Fatalf("%s missing gap %s", test.file, test.gap)
		}
	}
}

// TestNodeInfoReferenceMode preserves direction when parameter metadata crosses the query boundary.
func TestNodeInfoReferenceMode(t *testing.T) {
	for _, mode := range []string{basetypes.ReferenceReadOnly, basetypes.ReferenceWriteOnly, basetypes.ReferenceReadWrite, basetypes.ReferencePointer} {
		info := nodeInfo(&basetypes.Node{Kind: basetypes.KindParam, Meta: map[string]any{basetypes.MetaReferenceMode: mode}})
		if info.ReferenceMode != mode {
			t.Fatalf("reference mode=%q want %q", info.ReferenceMode, mode)
		}
	}
}
