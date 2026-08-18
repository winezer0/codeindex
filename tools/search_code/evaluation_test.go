package searchcode

import (
	"context"
	"testing"
	"time"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

func TestAuditQueryEvaluationSet(t *testing.T) {
	store := graph_memory.New()
	store.AddBatchContext(context.Background(), []*basetypes.Node{
		{ID: "auth.go::Authenticate", Kind: basetypes.KindFunction, Name: "Authenticate", QualName: "auth.Authenticate", FilePath: "auth.go", Language: "go"},
		{ID: "exec.go::RunCommand", Kind: basetypes.KindFunction, Name: "RunCommand", QualName: "exec.RunCommand", FilePath: "exec.go", Language: "go"},
		{ID: "file.go::WriteFile", Kind: basetypes.KindFunction, Name: "WriteFile", QualName: "files.WriteFile", FilePath: "file.go", Language: "go"},
		{ID: "db.go::ExecuteQuery", Kind: basetypes.KindFunction, Name: "ExecuteQuery", QualName: "db.ExecuteQuery", FilePath: "db.go", Language: "go"},
	}, nil)
	searcher, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		query string
		want  string
	}{
		{query: "认证", want: "auth.go::Authenticate"},
		{query: "命令执行", want: "exec.go::RunCommand"},
		{query: "文件写入", want: "file.go::WriteFile"},
		{query: "sql query", want: "db.go::ExecuteQuery"},
	}

	var totalLatency time.Duration
	var maxLatency time.Duration
	var top1, top5, results int
	var reciprocalRank float64
	const repetitions = 16
	for _, test := range cases {
		started := time.Now()
		var hits []Hit
		for repetition := 0; repetition < repetitions; repetition++ {
			var err error
			hits, err = searcher.Search(context.Background(), Request{Query: test.query, Limit: 5})
			if err != nil {
				t.Fatalf("query %q: %v", test.query, err)
			}
		}
		latency := time.Since(started)
		perQueryLatency := latency / repetitions
		totalLatency += perQueryLatency
		if perQueryLatency > maxLatency {
			maxLatency = perQueryLatency
		}
		results += len(hits)
		rank := 0
		for index, hit := range hits {
			if hit.Node != nil && hit.Node.ID == test.want {
				rank = index + 1
				break
			}
		}
		if rank == 1 {
			top1++
		}
		if rank > 0 {
			top5++
			reciprocalRank += 1.0 / float64(rank)
		}
	}

	total := float64(len(cases))
	recallAt1 := float64(top1) / total
	recallAt5 := float64(top5) / total
	mrr := reciprocalRank / total
	averageLatency := totalLatency / time.Duration(len(cases))
	t.Logf("metrics: recall@1=%.2f recall@5=%.2f mrr=%.2f avg_latency=%s max_latency=%s avg_results=%.2f", recallAt1, recallAt5, mrr, averageLatency, maxLatency, float64(results)/total)
	if top5 != len(cases) {
		t.Fatalf("recall@5 = %.2f, want 1.00", recallAt5)
	}
}
