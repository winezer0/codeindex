package testdata_indexer_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/resolver"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/tsmgr"
	"go.uber.org/zap"
)

type indexerGoEdgeDiff struct {
	Added   []*basetypes.Edge     `json:"added"`
	Removed []*basetypes.Edge     `json:"removed"`
	Updated []indexerGoEdgeUpdate `json:"updated"`
}

type indexerGoEdgeUpdate struct {
	Before *basetypes.Edge `json:"before"`
	After  *basetypes.Edge `json:"after"`
}

type indexerGoEdgeKindSummary struct {
	Kind    basetypes.EdgeKind `json:"kind"`
	Added   int                `json:"added"`
	Removed int                `json:"removed"`
	Updated int                `json:"updated"`
}

type indexerGoLooseKey struct {
	From     string
	Kind     basetypes.EdgeKind
	FilePath string
	Line     int
}

func indexerGoRepoRootDir(t *testing.T) string {
	t.Helper()
	repoRoot, err := filepath.Abs(filepath.Join(".."))
	require.NoError(t, err)
	return repoRoot
}

func indexerGoParseTestdata(t *testing.T, g graph_store.Store) {
	t.Helper()

	repoRoot := indexerGoRepoRootDir(t)
	root := filepath.Join(repoRoot, "testdata", "go")

	reg := tsmgr.NewRegistry()
	reg.RegisterAll()

	var relPaths []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if filepath.Ext(path) != ".go" {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		relPaths = append(relPaths, filepath.ToSlash(rel))
		return nil
	})
	require.NoError(t, err)
	sort.Strings(relPaths)

	for _, rel := range relPaths {
		abs := filepath.Join(root, filepath.FromSlash(rel))
		src, err := os.ReadFile(abs)
		require.NoError(t, err)

		ext, ok := reg.GetByLanguage("go")
		require.True(t, ok)
		res, err := ext.Extract(rel, src, nil)
		require.NoError(t, err)
		require.NoError(t, g.AddBatchContext(context.Background(), res.Nodes, res.Edges))
	}
}

func indexerGoCloneEdges(edges []*basetypes.Edge) []*basetypes.Edge {
	out := make([]*basetypes.Edge, 0, len(edges))
	for _, e := range edges {
		if e == nil {
			continue
		}
		copyEdge := *e
		if e.Meta != nil {
			copyEdge.Meta = make(map[string]any, len(e.Meta))
			for key, value := range e.Meta {
				copyEdge.Meta[key] = value
			}
		}
		out = append(out, &copyEdge)
	}
	return out
}

func indexerGoCloneNodesWithScope(t *testing.T, nodes []*basetypes.Node) []*basetypes.Node {
	t.Helper()
	// Parser-only seed nodes may be unscoped; the indexed graph supplies the
	// canonical repository scope needed by the independent strict resolver graph.
	var scopeTemplate *basetypes.Node
	for _, node := range nodes {
		if node != nil && node.ScopeID != "" {
			scopeTemplate = node
			break
		}
	}
	require.NotNil(t, scopeTemplate, "indexed graph must contain a scoped node")

	out := make([]*basetypes.Node, 0, len(nodes))
	for _, node := range nodes {
		if node == nil {
			continue
		}
		clone := *node
		if clone.ScopeID == "" {
			clone.ScopeID = scopeTemplate.ScopeID
			clone.WorkspaceID = scopeTemplate.WorkspaceID
			clone.ProjectID = scopeTemplate.ProjectID
			clone.RepoPrefix = scopeTemplate.RepoPrefix
		}
		// Keep the node ID consistent with the injected scope. The production
		// indexer performs the same rewrite before persisting scoped nodes.
		clone.InitID()
		if clone.Meta != nil {
			if _, ok := clone.Meta[basetypes.MetaContractNodeID].(string); ok {
				clone.Meta[basetypes.MetaContractNodeID] = clone.ID
			}
		}
		out = append(out, &clone)
	}
	return out
}

func indexerGoBucketEdgesByFullKey(edges []*basetypes.Edge) map[basetypes.EdgeKey][]*basetypes.Edge {
	out := make(map[basetypes.EdgeKey][]*basetypes.Edge, len(edges))
	for _, e := range edges {
		if e == nil {
			continue
		}
		out[basetypes.EdgeKeyOf(e)] = append(out[basetypes.EdgeKeyOf(e)], e)
	}
	return out
}

func indexerGoIsStubTarget(to string) bool {
	if basetypes.IsUnresolvedTarget(to) {
		return true
	}
	tn := basetypes.ParseToNode(to)
	return tn.IsResolved && tn.Ecosys != ""
}

func indexerGoTrailingSym(id string) string {
	// Unified format: extract Name via ParseUnifiedNodeID
	if strings.HasPrefix(id, basetypes.ResolvedNodePrefix) || strings.HasPrefix(id, basetypes.UnresolvedNodePrefix) {
		tn := basetypes.ParseUnifiedNodeID(id)
		if tn.Method != "" {
			return indexerGoTrailingName(tn.Method)
		}
		if tn.Name != "" {
			return indexerGoTrailingName(tn.Name)
		}
		if tn.PkgName != "" {
			return indexerGoTrailingName(tn.PkgName)
		}
	}
	if basetypes.IsUnresolvedTarget(id) {
		id = basetypes.UnresolvedName(id)
	}
	return indexerGoTrailingName(id)
}

func indexerGoTrailingName(id string) string {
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

func indexerGoCoalesceUpgrades(added, removed []*basetypes.Edge) (updated []indexerGoEdgeUpdate, keptAdded, keptRemoved []*basetypes.Edge) {
	removedByLoose := make(map[indexerGoLooseKey][]*basetypes.Edge, len(removed))
	for _, e := range removed {
		if e == nil {
			continue
		}
		key := indexerGoLooseKey{From: indexerGoTrailingSym(e.From), Kind: e.Kind, FilePath: e.SourceFile, Line: e.Line}
		removedByLoose[key] = append(removedByLoose[key], e)
	}

	usedRemoved := map[*basetypes.Edge]bool{}
	usedAdded := map[*basetypes.Edge]bool{}

	for _, a := range added {
		if a == nil {
			continue
		}
		key := indexerGoLooseKey{From: indexerGoTrailingSym(a.From), Kind: a.Kind, FilePath: a.SourceFile, Line: a.Line}
		cands := removedByLoose[key]
		if len(cands) == 0 {
			continue
		}

		wantName := indexerGoTrailingSym(a.To)
		bestIdx := -1
		bestScore := -1
		for i, c := range cands {
			if c == nil || usedRemoved[c] {
				continue
			}
			score := indexerGoEdgeUpgradeScore(c.To, a.To, wantName)
			if score <= 0 {
				continue
			}
			if indexerGoIsStubTarget(c.To) {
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
		updated = append(updated, indexerGoEdgeUpdate{Before: b, After: a})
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

func indexerGoEdgeUpgradeScore(beforeTo, afterTo, wantName string) int {
	if beforeTo == afterTo {
		return 0
	}
	beforeName := indexerGoTrailingSym(beforeTo)
	afterName := indexerGoTrailingSym(afterTo)
	if beforeName != "" && (beforeName == wantName || beforeName == afterName) {
		return 3
	}
	beforeType := indexerGoTargetTypeOrPackageName(beforeTo)
	afterType := indexerGoTargetTypeOrPackageName(afterTo)
	if beforeType != "" && beforeType == afterType {
		return 2
	}
	return 0
}

func indexerGoTargetTypeOrPackageName(id string) string {
	tn := basetypes.ParseUnifiedNodeID(id)
	if tn.TypeName != "" {
		return tn.TypeName
	}
	if tn.PkgName != "" {
		return indexerGoTrailingName(tn.PkgName)
	}
	return ""
}

func indexerGoDiffEdges(before, after []*basetypes.Edge) indexerGoEdgeDiff {
	beforeBuckets := indexerGoBucketEdgesByFullKey(before)
	afterBuckets := indexerGoBucketEdgesByFullKey(after)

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

	updated, added2, removed2 := indexerGoCoalesceUpgrades(added, removed)
	return indexerGoEdgeDiff{Added: added2, Removed: removed2, Updated: updated}
}

func indexerGoSummarizeEdges(diff indexerGoEdgeDiff) []indexerGoEdgeKindSummary {
	stats := map[basetypes.EdgeKind]*indexerGoEdgeKindSummary{}
	get := func(k basetypes.EdgeKind) *indexerGoEdgeKindSummary {
		if s, ok := stats[k]; ok {
			return s
		}
		s := &indexerGoEdgeKindSummary{Kind: k}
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

	out := make([]indexerGoEdgeKindSummary, 0, len(stats))
	for _, v := range stats {
		out = append(out, *v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Kind < out[j].Kind })
	return out
}

func indexerGoWriteArtifacts(t *testing.T, outDir string, semanticEdges, resolvedEdges []*basetypes.Edge, diff indexerGoEdgeDiff, summary []indexerGoEdgeKindSummary) {
	t.Helper()

	require.NoError(t, os.MkdirAll(outDir, 0o755))

	semanticRaw, err := json.MarshalIndent(edgeReports(semanticEdges), "", "  ")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(outDir, "testdata-go-indexer-semantic.edges.json"), semanticRaw, 0o644))

	resolvedRaw, err := json.MarshalIndent(edgeReports(resolvedEdges), "", "  ")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(outDir, "testdata-go-indexer-resolved.edges.json"), resolvedRaw, 0o644))

	qualityRaw, err := json.MarshalIndent(buildEdgeQualitySummary("go", resolvedEdges), "", "  ")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(outDir, "testdata-go-indexer-quality.json"), qualityRaw, 0o644))

	addedRaw, err := json.MarshalIndent(edgeReports(diff.Added), "", "  ")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(outDir, "testdata-go-indexer-resolved.added_edges.json"), addedRaw, 0o644))

	updatedRaw, err := json.MarshalIndent(diff.Updated, "", "  ")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(outDir, "testdata-go-indexer-resolved.upgraded_edges.json"), updatedRaw, 0o644))

	diffRaw, err := json.MarshalIndent(diff, "", "  ")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(outDir, "testdata-go-indexer-resolved.diff.json"), diffRaw, 0o644))

	summaryRaw, err := json.MarshalIndent(summary, "", "  ")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(outDir, "testdata-go-indexer-resolved.diff_summary.json"), summaryRaw, 0o644))
}

// TestIndexer_TestdataGo_DeltaEdges compares edge differences between Parser extraction and Resolver invocation
func TestIndexer_TestdataGo_DeltaEdges(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping testdata indexer fixture in short mode")
	}
	repoRoot := indexerGoRepoRootDir(t)
	absRoot := filepath.Join(repoRoot, "testdata", "go")

	// Phase 1 equivalent: directly use extractor to parse all Go files
	g := graph_memory.New()
	indexerGoParseTestdata(t, g)
	indexGraph := graph_memory.New()

	logger := zap.NewNop()
	cfg := indexer.DefaultConfig()
	cfg.CrashIsolation = false
	cfg.EnableLSP = false
	cfg.EnableSCIP = false
	cfg.MaxWorkers = 1

	reg := tsmgr.NewRegistry()
	reg.RegisterAll()

	idx, err := indexer.New(indexGraph, reg, cfg, logger)
	require.NoError(t, err)
	defer func() { _ = idx.Close() }()

	res, err := idx.IndexCtx(t.Context(), absRoot)
	require.NoError(t, err)
	require.NotNil(t, res)

	// Save edges after IndexCtx (including Resolver results)
	resolvedEdges := indexerGoCloneEdges(graph_testutil.AllEdges(t, context.Background(), idx.Graph()))

	// Create an independent resolver from the parsed graph, run ResolveAll to get resolved edges
	resolverGraph := graph_memory.New()
	clonedNodes := indexerGoCloneNodesWithScope(t, graph_testutil.AllNodes(t, context.Background(), indexGraph))
	for _, n := range clonedNodes {
		if n != nil {
			require.NoErrorf(t, resolverGraph.AddNodeContext(context.Background(), n), "clone node %s scope=%q workspace=%q repo_prefix=%q project=%q", n.ID, n.ScopeID, n.WorkspaceID, n.RepoPrefix, n.ProjectID)
		}
	}
	for _, e := range resolvedEdges {
		if e != nil {
			require.NoError(t, resolverGraph.AddEdgeContext(context.Background(), e))
		}
	}
	r := resolver.New(resolverGraph)
	resolverStats, err := r.ResolveAll(context.Background())
	require.NoError(t, err)
	require.NotNil(t, resolverStats)
	finalEdges := indexerGoCloneEdges(graph_testutil.AllEdges(t, context.Background(), resolverGraph))

	diff := indexerGoDiffEdges(resolvedEdges, finalEdges)
	summary := indexerGoSummarizeEdges(diff)
	requireResolvedQualityBudget(t, "go", finalEdges)

	outDir := filepath.Join(repoRoot, "testdata-indexer", "reports")
	indexerGoWriteArtifacts(t, outDir, resolvedEdges, finalEdges, diff, summary)

	t.Logf("resolver delta added edges: %d, removed edges: %d, upgraded edges: %d", len(diff.Added), len(diff.Removed), len(diff.Updated))
	t.Logf("resolver stats: resolved=%d", resolverStats)
	for _, s := range summary {
		t.Logf("SUMMARY: kind=%s added=%d removed=%d upgraded=%d", s.Kind, s.Added, s.Removed, s.Updated)
	}
	for _, e := range diff.Added {
		t.Logf("ADDED: %s --%s--> %s (%s:%d) origin=%s conf=%.2f", e.From, e.Kind, e.To, e.SourceFile, e.Line, e.Origin, basetypes.OriginScore(e.Origin))
	}
	for _, u := range diff.Updated {
		t.Logf("UPGRADED: %s --%s--> %s (%s:%d) from=%s to=%s origin=%s conf=%.2f",
			u.After.From, u.After.Kind, u.After.To, u.After.SourceFile, u.After.Line,
			u.Before.To, u.After.To, u.After.Origin, basetypes.OriginScore(u.After.Origin),
		)
	}

	// Basic assertion: indexing should produce output
	require.Greater(t, res.FileCount, 0)
	require.Greater(t, res.NodeCount, 0)

	_ = strconv.Itoa // ensure import usage
}
