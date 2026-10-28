// Command codeindex-storage prints a read-only SQLite space baseline as JSON.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
)

const storageDatabaseRequiredError = "database path is required (-db)"

// main emits one complete baseline or exits with an explicit collection error.
func main() {
	path := flag.String("db", "", "Indexed SQLite database path")
	samples := flag.Int("samples", 0, "Repeated read samples per query; 0 disables measurements")
	flag.Parse()
	if err := run(context.Background(), *path, *samples); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// run validates an existing indexed database before writing its space report.
func run(ctx context.Context, path string, samples int) (runErr error) {
	if path == "" {
		return fmt.Errorf(storageDatabaseRequiredError)
	}
	store, err := graph_sqlite.OpenReadOnly(path)
	if err != nil {
		return err
	}
	defer func() {
		if err := store.Close(); runErr == nil {
			runErr = err
		}
	}()
	stats, err := store.CollectStorageStats(ctx)
	if err != nil {
		return err
	}
	if samples != 0 {
		stats.ReadBenchmarks, err = store.MeasureStorageReads(ctx, samples)
		if err != nil {
			return err
		}
	}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(stats)
}
