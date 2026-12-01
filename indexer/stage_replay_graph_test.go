package indexer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer/internal/sourcewalk"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

type replayGraphIdentity struct {
	Facts                                     string
	MetaTypes                                 string
	Nodes, Edges, Bindings, Constants, Scopes int
}

// replayRowsHash hashes sorted complete row digests without retaining serialized graph rows.
func replayRowsHash[T any](rows []T) (string, error) {
	values := make([]string, len(rows))
	for i, row := range rows {
		var err error
		values[i], err = replayValueHash(row)
		if err != nil {
			return "", err
		}
	}
	sort.Strings(values)
	return replayValueHash(values)
}

// replayGraphHash checks complete graph facts and the dynamic metadata types used by cloning.
func replayGraphHash(ctx context.Context, graph *graph_memory.Graph) (replayGraphIdentity, error) {
	nodes, err := graph_store.ReadAllNodesStrict(ctx, graph)
	if err != nil {
		return replayGraphIdentity{}, err
	}
	edges, err := graph_store.ReadAllEdgesStrict(ctx, graph)
	if err != nil {
		return replayGraphIdentity{}, err
	}
	bindings := graph.SnapshotImportBindings()
	scopes, err := graph.ListScopesContext(ctx, scope.ScopeFilter{})
	if err != nil {
		return replayGraphIdentity{}, err
	}
	sidecars, err := graph.SidecarSnapshotContext(ctx)
	if err != nil {
		return replayGraphIdentity{}, err
	}
	types := make(map[string]int)
	for _, node := range nodes {
		if node != nil {
			replayMetaTypes(reflect.ValueOf(node.Meta), types)
		}
	}
	for _, edge := range edges {
		if edge != nil {
			replayMetaTypes(reflect.ValueOf(edge.Meta), types)
		}
	}
	n, err := replayRowsHash(nodes)
	if err != nil {
		return replayGraphIdentity{}, err
	}
	e, err := replayRowsHash(edges)
	if err != nil {
		return replayGraphIdentity{}, err
	}
	b, err := replayRowsHash(bindings)
	if err != nil {
		return replayGraphIdentity{}, err
	}
	s, err := replayRowsHash(scopes)
	if err != nil {
		return replayGraphIdentity{}, err
	}
	c, err := replayRowsHash(sidecars.ConstantValues)
	if err != nil {
		return replayGraphIdentity{}, err
	}
	facts, err := replayValueHash([]string{n, e, b, s, c})
	if err != nil {
		return replayGraphIdentity{}, err
	}
	typeHash, err := replayValueHash(types)
	return replayGraphIdentity{Facts: facts, MetaTypes: typeHash, Nodes: len(nodes), Edges: len(edges),
		Bindings: len(bindings), Constants: len(sidecars.ConstantValues), Scopes: len(scopes)}, err
}

// replayMetaTypes distinguishes typed evidence from JSON-equivalent generic containers.
func replayMetaTypes(value reflect.Value, counts map[string]int) {
	if !value.IsValid() {
		return
	}
	switch value.Kind() {
	case reflect.Interface:
		if !value.IsNil() {
			child := value.Elem()
			counts[child.Type().String()]++
			replayMetaTypes(child, counts)
		}
	case reflect.Pointer:
		if !value.IsNil() {
			replayMetaTypes(value.Elem(), counts)
		}
	case reflect.Map:
		iter := value.MapRange()
		for iter.Next() {
			replayMetaTypes(iter.Value(), counts)
		}
	case reflect.Slice, reflect.Array:
		for i := 0; i < value.Len(); i++ {
			replayMetaTypes(value.Index(i), counts)
		}
	case reflect.Struct:
		for i := 0; i < value.NumField(); i++ {
			if value.Field(i).CanInterface() {
				replayMetaTypes(value.Field(i), counts)
			}
		}
	}
}

// replayPendingSnapshot retains every pending fact while reading the bounded production store.
func replayPendingSnapshot(ctx context.Context, idx *Indexer) ([]basetypes.DataflowFact, error) {
	var facts []basetypes.DataflowFact
	_, err := idx.pendingDataflowStore.Process(ctx, 512, func(batch []basetypes.DataflowFact) ([]basetypes.DataflowFact, int, error) {
		for _, fact := range batch {
			facts = append(facts, basetypes.CloneDataflowFact(fact))
		}
		return batch, 0, nil
	})
	if err != nil {
		return nil, err
	}
	// A fixed order isolates retries from parallel parser completion order; final facts must still match indexing.
	type item struct {
		hash string
		fact basetypes.DataflowFact
	}
	items := make([]item, len(facts))
	for i, fact := range facts {
		hash, err := replayValueHash(fact)
		if err != nil {
			return nil, err
		}
		items[i] = item{hash, fact}
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].hash < items[j].hash })
	for i := range facts {
		facts[i] = items[i].fact
	}
	return facts, nil
}

// replayWalkFiles reuses production source discovery outside all stage timers.
func replayWalkFiles(ctx context.Context, idx *Indexer) ([]sourcewalk.WalkedFile, error) {
	result, err := sourcewalk.Walk(ctx, sourcewalk.Options{RootPath: idx.rootPath, MaxFileSize: idx.config.MaxFileSize,
		ExclusionPolicy: idx.prectx.ExclusionPolicy, Detector: idx.transforms})
	return result.Files, err
}

// replaySourceHash fingerprints all external input bytes, including files excluded from indexing.
func replaySourceHash(root string) (string, error) {
	var rows []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		hash := sha256.New()
		_, copyErr := io.Copy(hash, file)
		closeErr := file.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rows = append(rows, filepath.ToSlash(rel)+":"+hex.EncodeToString(hash.Sum(nil)))
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Strings(rows)
	return replayValueHash(rows)
}

// replayValidatePaths keeps diagnostic outputs outside the immutable input repository.
func replayValidatePaths(root, output string) error {
	rel, err := filepath.Rel(root, output)
	if err != nil {
		return err
	}
	if rel == "." || rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("replay output must be outside source root")
	}
	return nil
}
