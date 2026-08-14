package commentstrip

import (
	"strings"
	"sync"
	"testing"
)

func TestStripLargeSource(t *testing.T) {
	const lineCount = 10000
	input := strings.Repeat("value := 1 // removed\n", lineCount)

	got := mustStrip(t, input, "go", Options{})
	if strings.Count(got, "\n") != lineCount || strings.Contains(got, "removed") {
		t.Fatalf("large source was not stripped correctly: lines=%d", strings.Count(got, "\n"))
	}
}

func TestStripConcurrentCalls(t *testing.T) {
	const workers = 16
	input := "value := \"// kept\" // removed\n"
	want := mustStrip(t, input, "go", Options{})

	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got := mustStrip(t, input, "go", Options{})
			if got != want {
				t.Errorf("concurrent result = %q, want %q", got, want)
			}
		}()
	}
	wg.Wait()
}
