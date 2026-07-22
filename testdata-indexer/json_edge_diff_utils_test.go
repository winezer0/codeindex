package testdata_indexer_test

import (
	"encoding/json"
	"os"
	"sort"
	"strings"

	"github.com/winezer0/parser/basetypes"
)

type EdgeJSONDiff struct {
	Added   []*basetypes.Edge `json:"added"`
	Removed []*basetypes.Edge `json:"removed"`
	Updated []EdgeJSONUpdate  `json:"updated"`
}

type EdgeJSONUpdate struct {
	Before *basetypes.Edge `json:"before"`
	After  *basetypes.Edge `json:"after"`
}

type EdgeKindSummary struct {
	Kind    basetypes.EdgeKind `json:"kind"`
	Added   int                `json:"added"`
	Removed int                `json:"removed"`
	Updated int                `json:"updated"`
}

func DiffEdges(before, after []*basetypes.Edge) EdgeJSONDiff {
	beforeBuckets := bucketEdgesByFullKey(before)
	afterBuckets := bucketEdgesByFullKey(after)

	added := make([]*basetypes.Edge, 0)
	removed := make([]*basetypes.Edge, 0)

	keys := make([]basetypes.EdgeKey, 0, len(beforeBuckets)+len(afterBuckets))
	seen := map[basetypes.EdgeKey]bool{}
	for k := range beforeBuckets {
		if !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	for k := range afterBuckets {
		if !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		if a.From != b.From {
			return a.From < b.From
		}
		if a.FilePath != b.FilePath {
			return a.FilePath < b.FilePath
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		return a.To < b.To
	})

	for _, k := range keys {
		b := beforeBuckets[k]
		a := afterBuckets[k]
		if len(a) > len(b) {
			added = append(added, a[len(b):]...)
		} else if len(b) > len(a) {
			removed = append(removed, b[len(a):]...)
		}
	}

	updated, added2, removed2 := coalesceUpgrades(added, removed)
	return EdgeJSONDiff{Added: added2, Removed: removed2, Updated: updated}
}

func SummarizeEdgeDiff(diff EdgeJSONDiff) []EdgeKindSummary {
	stats := map[basetypes.EdgeKind]*EdgeKindSummary{}
	get := func(k basetypes.EdgeKind) *EdgeKindSummary {
		if s, ok := stats[k]; ok {
			return s
		}
		s := &EdgeKindSummary{Kind: k}
		stats[k] = s
		return s
	}

	for _, e := range diff.Added {
		if e == nil {
			continue
		}
		get(e.Kind).Added++
	}
	for _, e := range diff.Removed {
		if e == nil {
			continue
		}
		get(e.Kind).Removed++
	}
	for _, u := range diff.Updated {
		if u.After == nil {
			continue
		}
		get(u.After.Kind).Updated++
	}

	out := make([]EdgeKindSummary, 0, len(stats))
	for _, v := range stats {
		out = append(out, *v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Kind < out[j].Kind })
	return out
}

func DiffEdgeJSONFiles(beforePath, afterPath string) (EdgeJSONDiff, error) {
	before, err := readEdgesJSON(beforePath)
	if err != nil {
		return EdgeJSONDiff{}, err
	}
	after, err := readEdgesJSON(afterPath)
	if err != nil {
		return EdgeJSONDiff{}, err
	}
	return DiffEdges(before, after), nil
}

func readEdgesJSON(path string) ([]*basetypes.Edge, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var edges []*basetypes.Edge
	if err := json.Unmarshal(raw, &edges); err != nil {
		return nil, err
	}
	return edges, nil
}

func bucketEdgesByFullKey(edges []*basetypes.Edge) map[basetypes.EdgeKey][]*basetypes.Edge {
	out := make(map[basetypes.EdgeKey][]*basetypes.Edge, len(edges))
	for _, e := range edges {
		if e == nil {
			continue
		}
		out[basetypes.EdgeKeyOf(e)] = append(out[basetypes.EdgeKeyOf(e)], e)
	}
	return out
}

type edgeLooseKey struct {
	From     string
	Kind     basetypes.EdgeKind
	FilePath string
	Line     int
}

func coalesceUpgrades(added, removed []*basetypes.Edge) (updated []EdgeJSONUpdate, keptAdded, keptRemoved []*basetypes.Edge) {
	removedByLoose := make(map[edgeLooseKey][]*basetypes.Edge, len(removed))
	for _, e := range removed {
		if e == nil {
			continue
		}
		lk := edgeLooseKey{From: trailingSym(e.From), Kind: e.Kind, FilePath: e.SourceFile, Line: e.Line}
		removedByLoose[lk] = append(removedByLoose[lk], e)
	}

	usedRemoved := map[*basetypes.Edge]bool{}
	usedAdded := map[*basetypes.Edge]bool{}

	for _, a := range added {
		if a == nil {
			continue
		}
		lk := edgeLooseKey{From: trailingSym(a.From), Kind: a.Kind, FilePath: a.SourceFile, Line: a.Line}
		cands := removedByLoose[lk]
		if len(cands) == 0 {
			continue
		}

		wantName := trailingSym(a.To)
		bestIdx := -1
		bestScore := -1
		for i, c := range cands {
			if c == nil || usedRemoved[c] {
				continue
			}
			score := edgeUpgradeScore(c.To, a.To, wantName)
			if score <= 0 {
				continue
			}
			if isStubTarget(c.To) {
				score += 2
			}
			if score > bestScore {
				bestScore = score
				bestIdx = i
			}
		}
		if bestIdx < 0 {
			continue
		}
		b := cands[bestIdx]
		if b == nil || usedRemoved[b] || a.To == b.To {
			continue
		}

		usedRemoved[b] = true
		usedAdded[a] = true
		updated = append(updated, EdgeJSONUpdate{Before: b, After: a})
	}

	for _, a := range added {
		if a == nil || usedAdded[a] {
			continue
		}
		keptAdded = append(keptAdded, a)
	}
	for _, r := range removed {
		if r == nil || usedRemoved[r] {
			continue
		}
		keptRemoved = append(keptRemoved, r)
	}

	sort.Slice(updated, func(i, j int) bool {
		a, b := updated[i].After, updated[j].After
		if a.From != b.From {
			return a.From < b.From
		}
		if a.SourceFile != b.SourceFile {
			return a.SourceFile < b.SourceFile
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		return a.To < b.To
	})
	return updated, keptAdded, keptRemoved
}

func edgeUpgradeScore(beforeTo, afterTo, wantName string) int {
	if beforeTo == afterTo {
		return 0
	}
	beforeName := trailingSym(beforeTo)
	afterName := trailingSym(afterTo)
	if beforeName != "" && (beforeName == wantName || beforeName == afterName) {
		return 3
	}
	beforeType := targetTypeOrPackageName(beforeTo)
	afterType := targetTypeOrPackageName(afterTo)
	if beforeType != "" && beforeType == afterType {
		return 2
	}
	return 0
}

func targetTypeOrPackageName(id string) string {
	tn := basetypes.ParseUnifiedNodeID(id)
	if tn.TypeName != "" {
		return tn.TypeName
	}
	if tn.PkgName != "" {
		return trailingSym(tn.PkgName)
	}
	return ""
}

func isStubTarget(to string) bool {
	if basetypes.IsUnresolvedTarget(to) {
		return true
	}
	tn := basetypes.ParseToNode(to)
	return tn.IsResolved && tn.Ecosys != ""
}

func trailingSym(id string) string {
	// Unified format: extract Name via ParseUnifiedNodeID
	if strings.HasPrefix(id, basetypes.ResolvedNodePrefix) || strings.HasPrefix(id, basetypes.UnresolvedNodePrefix) {
		tn := basetypes.ParseUnifiedNodeID(id)
		if tn.Method != "" {
			return trailingName(tn.Method)
		}
		if tn.Name != "" {
			return trailingName(tn.Name)
		}
		if tn.PkgName != "" {
			return trailingName(tn.PkgName)
		}
	}
	if basetypes.IsUnresolvedTarget(id) {
		id = basetypes.UnresolvedName(id)
	}
	return trailingName(id)
}

func trailingName(id string) string {
	if i := strings.LastIndex(id, "::"); i >= 0 {
		id = id[i+2:]
	}
	if i := strings.LastIndex(id, "."); i >= 0 {
		id = id[i+1:]
	}
	if i := strings.LastIndex(id, "/"); i >= 0 {
		id = id[i+1:]
	}
	if i := strings.Index(id, "#"); i >= 0 {
		id = id[:i]
	}
	return strings.TrimSpace(id)
}
