package graph_memory

// BulkSetCloneShingles is the in-memory implementation of the symbol-fingerprint
// batch-write interface. Bulk-stores fingerprint data (node ID -> fingerprint array) for
// the specified repo, directly overwriting any old data. The internal code deep-copies the
// incoming slice to prevent later external mutation of the original slice from corrupting
// the stored data. An empty input collection ends immediately without performing any
// operation.
func (g *Graph) BulkSetCloneShingles(repoPrefix string, rows map[string][]uint64) error {
	if len(rows) == 0 {
		return nil
	}
	g.cloneShinglesMu.Lock()
	defer g.cloneShinglesMu.Unlock()
	if g.cloneShingles == nil {
		g.cloneShingles = make(map[string]cloneShingleEntry, len(rows))
	}
	for id, sh := range rows {
		cp := make([]uint64, len(sh))
		copy(cp, sh)
		g.cloneShingles[id] = cloneShingleEntry{repoPrefix: repoPrefix, shingles: cp}
	}
	return nil
}

// DeleteCloneShingles is the in-memory implementation of the symbol-fingerprint delete
// interface. Deletes fingerprint data for the supplied node IDs; an empty list performs
// no operation and non-existent node IDs are silently skipped.
func (g *Graph) DeleteCloneShingles(nodeIDs []string) error {
	if len(nodeIDs) == 0 {
		return nil
	}
	g.cloneShinglesMu.Lock()
	defer g.cloneShinglesMu.Unlock()
	for _, id := range nodeIDs {
		if id == "" {
			continue
		}
		delete(g.cloneShingles, id)
	}
	return nil
}

// LoadCloneShingles is the in-memory implementation of the symbol-fingerprint read
// interface. Reads fingerprint data for all nodes under the specified repo prefix and
// returns a fresh map. The internal code deep-copies the fingerprint slices to prevent
// callers from mutating the original stored data. The interface always returns a non-nil
// map (empty when there is no data) and never returns an error.
func (g *Graph) LoadCloneShingles(repoPrefix string) (map[string][]uint64, error) {
	g.cloneShinglesMu.Lock()
	defer g.cloneShinglesMu.Unlock()
	out := make(map[string][]uint64)
	for id, entry := range g.cloneShingles {
		if entry.repoPrefix != repoPrefix {
			continue
		}
		cp := make([]uint64, len(entry.shingles))
		copy(cp, entry.shingles)
		out[id] = cp
	}
	return out, nil
}
