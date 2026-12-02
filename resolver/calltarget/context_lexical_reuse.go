package calltarget

import (
	"context"
	"sync"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/lexical"
)

// buildPendingResolverContext refreshes graph indexes with the pending reader's
// existing ownership while borrowing only stage-bounded immutable lexical facts.
func (r *Resolver) buildPendingResolverContext(ctx context.Context) (*ResolverContext, error) {
	reuse := &r.lexicalReuse
	reuse.mu.Lock()
	defer reuse.mu.Unlock()
	var previous map[string]resolverLexicalSnapshot
	if reuse.users > 0 {
		previous = reuse.decoded
	}
	result, err := buildResolverContextForPurpose(ctx, r.graph, previous, resolverContextPending)
	if err == nil && result != nil && reuse.users > 0 {
		reuse.decoded = result.lexical.decoded
	}
	return result, err
}

// resolverLexicalSnapshot owns only detached, read-only facts keyed by exact wire content.
type resolverLexicalSnapshot struct {
	wire  string
	index *lexical.Index
}

// resolverLexicalReuse bounds retained facts to explicitly active resolution rounds.
type resolverLexicalReuse struct {
	mu      sync.Mutex
	users   int
	decoded map[string]resolverLexicalSnapshot
}

// ReuseLexicalSnapshots enables exact file-snapshot reuse until every returned release is called.
// Mutable graph, package, candidate and reaching-definition indexes are always rebuilt.
// Release is idempotent and clears retained snapshots when the last active round ends.
func (r *Resolver) ReuseLexicalSnapshots() func() {
	reuse := &r.lexicalReuse
	reuse.mu.Lock()
	if reuse.users == 0 {
		reuse.decoded = make(map[string]resolverLexicalSnapshot)
	}
	reuse.users++
	reuse.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			reuse.mu.Lock()
			defer reuse.mu.Unlock()
			reuse.users--
			if reuse.users == 0 {
				reuse.decoded = nil
			}
		})
	}
}

// decodeResolverLexical revalidates changed content and retains only files in the current snapshot.
func decodeResolverLexical(node *basetypes.Node, previous, current map[string]resolverLexicalSnapshot) (*lexical.Index, error) {
	wire, valid := node.Meta[basetypes.MetaLexicalSnapshot].(string)
	if valid && wire != "" {
		if entry, ok := previous[node.ID]; ok && entry.wire == wire {
			current[node.ID] = entry
			return entry.index, nil
		}
	}
	index, err := lexical.Decode(node)
	if err == nil && index != nil && current != nil {
		current[node.ID] = resolverLexicalSnapshot{wire: wire, index: index}
	}
	return index, err
}
