package searchcode

import (
	"sort"
	"strings"

	"github.com/winezer0/parser/basetypes"
)

type candidate struct {
	node          *basetypes.Node
	score         float64
	stages        map[string]bool
	terms         map[string]bool
	stageRanks    map[string]int
	stageScores   map[string]float64
	inEdges       []*basetypes.Edge
	outEdges      []*basetypes.Edge
	contextLoaded bool
}

func (c *candidate) add(stage, term string, score float64) {
	c.addRank(stage, term, 0, score)
}

func (c *candidate) addRank(stage, term string, rank int, score float64) {
	if c.stages == nil {
		c.stages = make(map[string]bool)
	}
	if c.terms == nil {
		c.terms = make(map[string]bool)
	}
	if c.stageRanks == nil {
		c.stageRanks = make(map[string]int)
	}
	if c.stageScores == nil {
		c.stageScores = make(map[string]float64)
	}
	c.stages[stage] = true
	if rank > 0 && (c.stageRanks[stage] == 0 || rank < c.stageRanks[stage]) {
		c.stageRanks[stage] = rank
	}
	if term != "" {
		c.terms[term] = true
	}
	if score > c.stageScores[stage] {
		c.stageScores[stage] = score
	}
}

func (c *candidate) finalize() {
	if c == nil {
		return
	}
	if c.stageRanks["exact"] == 1 {
		c.score = 1
		return
	}
	const rrfK = 60.0
	const maxWeight = 2.0
	weights := map[string]float64{"graph": 1.5, "fts": 1.25, "keyword": 1, "fallback": 0.5}
	rrf := 0.0
	for stage, rank := range c.stageRanks {
		if weight := weights[stage]; weight > 0 && rank > 0 {
			rrf += weight / (rrfK + float64(rank))
		}
	}
	if rrf > 0 {
		c.score = minFloat(0.99, rrf*(rrfK+1)/maxWeight)
		return
	}
	for _, score := range c.stageScores {
		if score > c.score {
			c.score = score
		}
	}
}

func lexicalScore(node *basetypes.Node, query, term string) float64 {
	if node == nil {
		return 0
	}
	query = strings.TrimSpace(strings.ToLower(query))
	term = strings.TrimSpace(strings.ToLower(term))
	for _, value := range []string{node.ID, node.QualName, node.Name} {
		value = strings.ToLower(value)
		switch {
		case value == query:
			return 1
		case value == term:
			return 0.86
		case strings.HasPrefix(value, query) && query != "":
			return 0.82
		case strings.Contains(value, query) && query != "":
			return 0.68
		case strings.Contains(value, term) && term != "":
			return 0.56
		}
	}
	return 0.45
}

func sortedCandidates(values map[string]*candidate) []*candidate {
	out := make([]*candidate, 0, len(values))
	for _, value := range values {
		value.finalize()
		out = append(out, value)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].score != out[j].score {
			return out[i].score > out[j].score
		}
		return out[i].node.ID < out[j].node.ID
	})
	return out
}

func stageList(stages map[string]bool) []string {
	order := []string{"exact", "keyword", "graph", "fts", "fallback"}
	result := make([]string, 0, len(stages))
	for _, stage := range order {
		if stages[stage] {
			result = append(result, stage)
		}
	}
	return result
}

func termList(terms map[string]bool) []string {
	result := make([]string, 0, len(terms))
	for term := range terms {
		result = append(result, term)
	}
	sort.Strings(result)
	return result
}

func minFloat(left, right float64) float64 {
	if left < right {
		return left
	}
	return right
}
