package dataflow

import (
	"fmt"
	"math/rand"
	"reflect"
	"slices"
	"sort"
	"testing"

	"github.com/winezer0/parser/basetypes"
)

func testSignatureInvocations(size int) []conservativeInvocation {
	result := make([]conservativeInvocation, size)
	for i := range result {
		// Each exact signature occurs multiple times, but payloads identify
		// individual entries so changes in tie order remain observable.
		n := i % (size/4 + 1)
		result[i] = conservativeInvocation{
			call: &basetypes.Edge{From: fmt.Sprintf("caller-%d", n%32), To: fmt.Sprintf("target-%d", n%11),
				Kind: basetypes.EdgeCalls, Line: n, SourceCol: n%7 + 1,
				Meta: map[string]any{"nested": map[string]string{"b": "2", "a": fmt.Sprint(n)}}},
			callResultBindings: []*basetypes.Edge{{From: fmt.Sprint(i)}},
		}
	}
	rand.New(rand.NewSource(42)).Shuffle(len(result), func(i, j int) { result[i], result[j] = result[j], result[i] })
	return result
}

func sortConservativeInvocationsUncached(invocations []conservativeInvocation) {
	sort.Slice(invocations, func(i, j int) bool {
		return basetypes.StableEdgeSignature(invocations[i].call) < basetypes.StableEdgeSignature(invocations[j].call)
	})
}

func TestConservativeInvocationSignatureSortParity(t *testing.T) {
	for _, size := range []int{0, 1, 2, 31, 256, 1024} {
		input := testSignatureInvocations(size)
		want, got := slices.Clone(input), slices.Clone(input)
		sortConservativeInvocationsUncached(want)
		sortConservativeInvocations(got)
		if !reflect.DeepEqual(want, got) {
			t.Fatalf("signature order or tie order changed for %d invocations", size)
		}
	}
}

func BenchmarkConservativeInvocationSignatureSort(b *testing.B) {
	input := testSignatureInvocations(8192)
	for _, test := range []struct {
		name string
		run  func([]conservativeInvocation)
	}{{"uncached", sortConservativeInvocationsUncached}, {"cached", sortConservativeInvocations}} {
		b.Run(test.name, func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				test.run(slices.Clone(input))
			}
		})
	}
}
