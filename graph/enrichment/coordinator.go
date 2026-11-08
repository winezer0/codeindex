package enrichment

import (
	"context"
	"errors"
	"sort"
	"sync"

	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

const invalidCoordinatorMessage = "graph enhancement: store and producer are required"

// Snapshot binds enhancement work to one base revision and its complete query snapshot.
type Snapshot struct {
	Identity string
	Revision string
	Facts    *graphquery.EnrichedFactSet
}

// Store publishes detached enhancements through the same source used by native queries.
type Store interface {
	CaptureEnhancement(context.Context) (Snapshot, error)
	ResolveFullValueFlowCandidates(context.Context, []string, FullValueFlowBudget) ([]FullValueFlowCandidate, error)
	PublishEnhancement(context.Context, string, *graphquery.EnrichedFactSet) error
}

// BuildRequest bounds extraction for native callable identities.
type BuildRequest struct {
	Candidates []FullValueFlowCandidate
	Budget     FullValueFlowBudget
}

// DiscoveredRequest binds a completed bounded discovery to its exact native query snapshot.
type DiscoveredRequest struct {
	BuildRequest
	SnapshotIdentity string
	Truncation       toolscontract.QueryTruncation
}

// Producer extracts deterministic facts without publishing or owning the active index.
type Producer interface {
	Produce(context.Context, BuildRequest) (*graphquery.EnrichedFactSet, error)
}

// Coordinator serializes revision-aware enhancement and retains each attempt's outcome.
type Coordinator struct {
	store    Store
	producer Producer
	gate     chan struct{}
	mu       sync.RWMutex
	statuses map[string]FullValueFlowUpgradeStatus
}

// NewCoordinator creates a bounded enhancer without acquiring another graph query owner.
func NewCoordinator(store Store, producer Producer) (*Coordinator, error) {
	if store == nil || producer == nil {
		return nil, errors.New(invalidCoordinatorMessage)
	}
	return &Coordinator{store: store, producer: producer, gate: make(chan struct{}, 1), statuses: make(map[string]FullValueFlowUpgradeStatus)}, nil
}

// ResolveFullValueFlowCandidates delegates discovery to the shared query snapshot.
func (c *Coordinator) ResolveFullValueFlowCandidates(ctx context.Context, ids []string, budget FullValueFlowBudget) ([]FullValueFlowCandidate, error) {
	return c.store.ResolveFullValueFlowCandidates(ctx, ids, NormalizeFullValueFlowBudget(budget))
}

// UpgradeFullValueFlow applies the default bounded extraction policy.
func (c *Coordinator) UpgradeFullValueFlow(ctx context.Context, candidates []FullValueFlowCandidate) error {
	return c.UpgradeFullValueFlowWithBudget(ctx, candidates, FullValueFlowBudget{})
}

// UpgradeFullValueFlowWithBudget coalesces identical attempts and commits against their exact snapshot.
func (c *Coordinator) UpgradeFullValueFlowWithBudget(ctx context.Context, candidates []FullValueFlowCandidate, budget FullValueFlowBudget) error {
	return c.upgrade(ctx, DiscoveredRequest{BuildRequest: BuildRequest{Candidates: candidates, Budget: budget}}, true)
}

// UpgradeDiscovered consumes completed discovery without spending its traversal budget twice.
func (c *Coordinator) UpgradeDiscovered(ctx context.Context, request DiscoveredRequest) error {
	return c.upgrade(ctx, request, false)
}

// upgrade serializes extraction and publication, optionally resolving dependencies for root-only callers.
func (c *Coordinator) upgrade(ctx context.Context, request DiscoveredRequest, expand bool) error {
	if ctx == nil {
		return toolscontract.ErrCapabilityUnavailable
	}
	select {
	case c.gate <- struct{}{}:
		defer func() { <-c.gate }()
	case <-ctx.Done():
		return ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	snapshot, err := c.store.CaptureEnhancement(ctx)
	if err != nil {
		return err
	}
	if request.SnapshotIdentity != "" && request.SnapshotIdentity != snapshot.Identity {
		return toolscontract.ErrRevisionMismatch
	}
	requested := NormalizeFullValueFlowCandidates(request.Candidates)
	for _, candidate := range requested {
		if candidate.Revision != "" && candidate.Revision != snapshot.Revision {
			return toolscontract.ErrRevisionMismatch
		}
	}
	budget := NormalizeFullValueFlowBudget(request.Budget)
	selected := requested
	var gaps []string
	if request.Truncation.Truncated {
		gaps = append([]string{graphquery.GapCandidateDiscoveryIncomplete}, request.Truncation.Reasons...)
	}
	if expand {
		selected, gaps, err = c.expand(ctx, requested, budget)
	}
	if err != nil {
		c.record(requested, snapshot.Revision, budget, FullValueFlowUpgradeStateFailed, nil, err)
		return err
	}
	selected = c.pending(selected, snapshot.Revision, budget)
	if len(selected) == 0 {
		return toolscontract.ErrCapabilityUnavailable
	}
	prioritizeRoots(selected, requested)
	if len(selected) > budget.MaxCandidates {
		c.record(selected[budget.MaxCandidates:], snapshot.Revision, budget, FullValueFlowUpgradeStateBudgetExhausted, nil, nil)
		selected = selected[:budget.MaxCandidates]
		gaps = append(gaps, graphquery.GapCandidateDiscoveryIncomplete, graphquery.TruncationMaxCandidates)
	}
	for index := range selected {
		selected[index].Revision = snapshot.Revision
	}
	facts, err := c.producer.Produce(ctx, BuildRequest{Candidates: selected, Budget: budget})
	if err != nil {
		c.record(selected, snapshot.Revision, budget, FullValueFlowUpgradeStateFailed, gaps, err)
		return err
	}
	if facts == nil {
		err = toolscontract.ErrCapabilityUnavailable
		c.record(selected, snapshot.Revision, budget, FullValueFlowUpgradeStateUnsupported, gaps, err)
		return err
	}
	if facts.Revision != "" && facts.Revision != snapshot.Revision {
		err = toolscontract.ErrRevisionMismatch
		c.record(selected, snapshot.Revision, budget, FullValueFlowUpgradeStateFailed, gaps, err)
		return err
	}
	facts = graphquery.CloneEnrichedFactSet(facts)
	facts.Revision, facts.Origin = snapshot.Revision, graphquery.FactOriginEnriched
	facts.CandidateKey = CandidateSetIdentity(selected)
	facts.GapCodes = NormalizeGapCodes(append(facts.GapCodes, gaps...))
	merged, err := mergeFacts(snapshot.Facts, facts)
	if err != nil {
		c.record(selected, snapshot.Revision, budget, FullValueFlowUpgradeStateFailed, facts.GapCodes, err)
		return err
	}
	err = c.store.PublishEnhancement(ctx, snapshot.Identity, merged)
	committed := err == nil
	var result interface{ PublicationCommitted() bool }
	if errors.As(err, &result) {
		committed = result.PublicationCommitted()
	}
	state := FullValueFlowUpgradeStateFailed
	if committed {
		state = FullValueFlowUpgradeStateUpgraded
	}
	c.record(selected, snapshot.Revision, budget, state, facts.GapCodes, err)
	return err
}

// expand preserves useful partial discovery and explicitly carries its loss into published facts.
func (c *Coordinator) expand(ctx context.Context, requested []FullValueFlowCandidate, budget FullValueFlowBudget) ([]FullValueFlowCandidate, []string, error) {
	ids := make([]string, 0, len(requested))
	for _, candidate := range requested {
		ids = append(ids, candidate.FunctionID)
	}
	if len(ids) == 0 {
		return nil, nil, nil
	}
	dependencies, err := c.store.ResolveFullValueFlowCandidates(ctx, ids, budget)
	if onlyUnavailable(err) {
		return requested, nil, nil
	}
	var incomplete *CandidateDiscoveryError
	var gaps []string
	if errors.As(err, &incomplete) && onlyDiscoveryLoss(err) {
		gaps = append([]string{graphquery.GapCandidateDiscoveryIncomplete}, incomplete.Truncation.Reasons...)
	} else if err != nil {
		return nil, nil, err
	}
	return NormalizeFullValueFlowCandidates(append(requested, dependencies...)), gaps, nil
}

// prioritizeRoots gives explicitly requested owners precedence within the candidate cap.
func prioritizeRoots(candidates, requested []FullValueFlowCandidate) {
	roots := make(map[string]bool, len(requested))
	for _, candidate := range requested {
		roots[CandidateIdentity(candidate)] = true
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		return roots[CandidateIdentity(candidates[i])] && !roots[CandidateIdentity(candidates[j])]
	})
}

// pending filters only attempts with identical revision, capability and effective budget.
func (c *Coordinator) pending(candidates []FullValueFlowCandidate, revision string, budget FullValueFlowBudget) []FullValueFlowCandidate {
	c.mu.RLock()
	defer c.mu.RUnlock()
	output := make([]FullValueFlowCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		if _, exists := c.statuses[UpgradeIdentity(candidate, revision, budget)]; !exists {
			output = append(output, candidate)
		}
	}
	return output
}

// record retains committed cleanup failures without misclassifying publication as uncommitted.
func (c *Coordinator) record(candidates []FullValueFlowCandidate, revision string, budget FullValueFlowBudget, state FullValueFlowUpgradeState, gaps []string, cause error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	message := ""
	if cause != nil {
		message = cause.Error()
	}
	origin := FullValueFlowOriginBaseFacts
	if state == FullValueFlowUpgradeStateUpgraded {
		origin = FullValueFlowOriginQueryOverlay
	}
	for _, candidate := range candidates {
		c.statuses[UpgradeIdentity(candidate, revision, budget)] = FullValueFlowUpgradeStatus{CandidateKey: CandidateIdentity(candidate), Revision: revision,
			State: state, Origin: origin, Capability: candidate.Capability, Budget: budget, GapCodes: NormalizeGapCodes(gaps), Error: message}
	}
}

// FullValueFlowUpgradeStatusSnapshot returns detached outcomes in deterministic order.
func (c *Coordinator) FullValueFlowUpgradeStatusSnapshot() []FullValueFlowUpgradeStatus {
	c.mu.RLock()
	defer c.mu.RUnlock()
	keys := make([]string, 0, len(c.statuses))
	for key := range c.statuses {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	output := make([]FullValueFlowUpgradeStatus, 0, len(keys))
	for _, key := range keys {
		status := c.statuses[key]
		status.GapCodes = append([]string(nil), status.GapCodes...)
		output = append(output, status)
	}
	return output
}

// FullValueFlowUpgradeStatus returns matching outcomes without substituting a different revision.
func (c *Coordinator) FullValueFlowUpgradeStatus(candidates []FullValueFlowCandidate) []FullValueFlowUpgradeStatus {
	wanted := NormalizeFullValueFlowCandidates(candidates)
	var output []FullValueFlowUpgradeStatus
	for _, status := range c.FullValueFlowUpgradeStatusSnapshot() {
		for _, candidate := range wanted {
			if status.CandidateKey == CandidateIdentity(candidate) && (candidate.Revision == "" || candidate.Revision == status.Revision) {
				output = append(output, status)
				break
			}
		}
	}
	return output
}
