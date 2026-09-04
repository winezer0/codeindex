package indexer

import (
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestWorkerCount(t *testing.T) {
	cases := []struct {
		name       string
		configured int
		want       int
	}{
		{name: "explicit worker count", configured: 4, want: 4},
		{name: "single worker", configured: 1, want: 1},
		{name: "zero uses logical CPUs", configured: 0, want: runtime.NumCPU()},
		{name: "negative uses logical CPUs", configured: -1, want: runtime.NumCPU()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, workerCount(tc.configured))
		})
	}
}
