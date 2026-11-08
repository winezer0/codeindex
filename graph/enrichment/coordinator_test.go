package enrichment

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

type enhancementTestStore struct {
	snapshot                             Snapshot
	captureErr, discoveryErr, publishErr error
	dependencies                         []FullValueFlowCandidate
	published                            *graphquery.EnrichedFactSet
	publications                         int
}

// CaptureEnhancement supplies a detached deterministic input snapshot.
func (store *enhancementTestStore) CaptureEnhancement(context.Context) (Snapshot, error) {
	return store.snapshot, store.captureErr
}

// ResolveFullValueFlowCandidates injects partial, absent or failed native discovery.
func (store *enhancementTestStore) ResolveFullValueFlowCandidates(context.Context, []string, FullValueFlowBudget) ([]FullValueFlowCandidate, error) {
	return store.dependencies, store.discoveryErr
}

// PublishEnhancement records the complete input snapshot used for publication.
func (store *enhancementTestStore) PublishEnhancement(_ context.Context, expected string, facts *graphquery.EnrichedFactSet) error {
	if expected != store.snapshot.Identity {
		return toolscontract.ErrRevisionMismatch
	}
	store.publications++
	store.published = facts
	return store.publishErr
}

type enhancementTestProducer func(context.Context, BuildRequest) (*graphquery.EnrichedFactSet, error)

// Produce executes an injected bounded extraction.
func (producer enhancementTestProducer) Produce(ctx context.Context, request BuildRequest) (*graphquery.EnrichedFactSet, error) {
	return producer(ctx, request)
}

type committedTestError struct{}

// Error identifies a cleanup failure after publication.
func (committedTestError) Error() string { return "committed cleanup failure" }

// PublicationCommitted preserves the independently committed outcome.
func (committedTestError) PublicationCommitted() bool { return true }

// testEnhancement constructs native coordinator inputs without audit dependencies.
func testEnhancement(t *testing.T, store *enhancementTestStore, producer enhancementTestProducer) *Coordinator {
	t.Helper()
	c, err := NewCoordinator(store, producer)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// TestNativeEnhancementCoordinatorOutcomes covers every externally observable attempt outcome.
func TestNativeEnhancementCoordinatorOutcomes(t *testing.T) {
	failure := errors.New("injected failure")
	for _, tc := range []struct {
		name                                                    string
		captureErr, discoveryErr, productionErr, publicationErr error
		facts                                                   *graphquery.EnrichedFactSet
		candidateRevision                                       string
		wantErr                                                 error
		state                                                   FullValueFlowUpgradeState
		publications                                            int
	}{
		{name: "success", facts: &graphquery.EnrichedFactSet{}, state: FullValueFlowUpgradeStateUpgraded, publications: 1},
		{name: "capture", captureErr: failure, wantErr: failure},
		{name: "stale_candidate", candidateRevision: "stale", wantErr: toolscontract.ErrRevisionMismatch},
		{name: "discovery", discoveryErr: failure, wantErr: failure, state: FullValueFlowUpgradeStateFailed},
		{name: "optional_discovery", discoveryErr: toolscontract.ErrCapabilityUnavailable, facts: &graphquery.EnrichedFactSet{}, state: FullValueFlowUpgradeStateUpgraded, publications: 1},
		{name: "producer", productionErr: failure, wantErr: failure, state: FullValueFlowUpgradeStateFailed},
		{name: "unsupported", wantErr: toolscontract.ErrCapabilityUnavailable, state: FullValueFlowUpgradeStateUnsupported},
		{name: "stale_facts", facts: &graphquery.EnrichedFactSet{Revision: "other"}, wantErr: toolscontract.ErrRevisionMismatch, state: FullValueFlowUpgradeStateFailed},
		{name: "publish", facts: &graphquery.EnrichedFactSet{}, publicationErr: failure, wantErr: failure, state: FullValueFlowUpgradeStateFailed, publications: 1},
		{name: "committed_cleanup", facts: &graphquery.EnrichedFactSet{}, publicationErr: committedTestError{}, wantErr: committedTestError{}, state: FullValueFlowUpgradeStateUpgraded, publications: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &enhancementTestStore{snapshot: Snapshot{Identity: "snapshot", Revision: "revision"}, captureErr: tc.captureErr, discoveryErr: tc.discoveryErr, publishErr: tc.publicationErr}
			c := testEnhancement(t, store, func(context.Context, BuildRequest) (*graphquery.EnrichedFactSet, error) {
				return tc.facts, tc.productionErr
			})
			candidate := FullValueFlowCandidate{FilePath: "a.go", FunctionID: "owner", Revision: tc.candidateRevision}
			err := c.UpgradeFullValueFlow(t.Context(), []FullValueFlowCandidate{candidate})
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("error=%v want=%v", err, tc.wantErr)
			}
			statuses := c.FullValueFlowUpgradeStatusSnapshot()
			if tc.state == "" {
				if len(statuses) != 0 {
					t.Fatalf("unexpected outcomes: %+v", statuses)
				}
			} else if len(statuses) != 1 || statuses[0].State != tc.state || statuses[0].Revision != "revision" {
				t.Fatalf("outcomes=%+v", statuses)
			}
			if store.publications != tc.publications {
				t.Fatalf("publications=%d want=%d", store.publications, tc.publications)
			}
			if len(statuses) > 0 {
				if err := c.UpgradeFullValueFlow(t.Context(), []FullValueFlowCandidate{candidate}); !errors.Is(err, toolscontract.ErrCapabilityUnavailable) && tc.discoveryErr == nil {
					t.Fatalf("identical attempt was not coalesced: %v", err)
				}
			}
		})
	}
}

// TestNativeEnhancementCoordinatorPartialDiscovery preserves truncation and root priority together.
func TestNativeEnhancementCoordinatorPartialDiscovery(t *testing.T) {
	root := FullValueFlowCandidate{FilePath: "z.go", FunctionID: "root"}
	helper := FullValueFlowCandidate{FilePath: "a.go", FunctionID: "helper"}
	store := &enhancementTestStore{snapshot: Snapshot{Identity: "snapshot", Revision: "revision"}, dependencies: []FullValueFlowCandidate{helper}, discoveryErr: &CandidateDiscoveryError{Truncation: toolscontract.QueryTruncation{Truncated: true, Reasons: []string{graphquery.TruncationMaxDepth}}}}
	var got BuildRequest
	c := testEnhancement(t, store, func(_ context.Context, request BuildRequest) (*graphquery.EnrichedFactSet, error) {
		got = request
		return &graphquery.EnrichedFactSet{}, nil
	})
	if err := c.UpgradeFullValueFlowWithBudget(t.Context(), []FullValueFlowCandidate{root}, FullValueFlowBudget{MaxCandidates: 1}); err != nil {
		t.Fatal(err)
	}
	if len(got.Candidates) != 1 || got.Candidates[0].FunctionID != "root" || got.Budget.MaxCandidates != 1 {
		t.Fatalf("request=%+v", got)
	}
	want := []string{graphquery.GapCandidateDiscoveryIncomplete, graphquery.TruncationMaxCandidates, graphquery.TruncationMaxDepth}
	if !reflect.DeepEqual(store.published.GapCodes, NormalizeGapCodes(want)) {
		t.Fatalf("gaps=%v", store.published.GapCodes)
	}
	statuses := c.FullValueFlowUpgradeStatusSnapshot()
	if len(statuses) != 2 {
		t.Fatalf("outcomes=%+v", statuses)
	}
	selected := c.FullValueFlowUpgradeStatus([]FullValueFlowCandidate{{FilePath: "z.go", FunctionID: "root", Revision: "other"}})
	if len(selected) != 0 {
		t.Fatalf("stale revision substituted: %+v", selected)
	}
	selected = c.FullValueFlowUpgradeStatus([]FullValueFlowCandidate{root})
	if len(selected) != 1 || selected[0].State != FullValueFlowUpgradeStateUpgraded {
		t.Fatalf("selected=%+v", selected)
	}
	selected[0].GapCodes[0] = "mutated"
	if c.FullValueFlowUpgradeStatus([]FullValueFlowCandidate{root})[0].GapCodes[0] == "mutated" {
		t.Fatal("status aliases internal state")
	}
}

// TestNativeEnhancementCoordinatorConcurrentCoalescing checks one producer and interruptible waiters.
func TestNativeEnhancementCoordinatorConcurrentCoalescing(t *testing.T) {
	store := &enhancementTestStore{snapshot: Snapshot{Identity: "snapshot", Revision: "revision"}}
	entered, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	c := testEnhancement(t, store, func(context.Context, BuildRequest) (*graphquery.EnrichedFactSet, error) {
		if calls.Add(1) == 1 {
			close(entered)
			<-release
		}
		return &graphquery.EnrichedFactSet{}, nil
	})
	candidates := []FullValueFlowCandidate{{FilePath: "a.go", FunctionID: "owner"}}
	first := make(chan error, 1)
	go func() { first <- c.UpgradeFullValueFlow(t.Context(), candidates) }()
	<-entered
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := c.UpgradeFullValueFlow(ctx, candidates); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled waiter: %v", err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 8)
	for range 8 {
		wg.Add(1)
		go func() { defer wg.Done(); results <- c.UpgradeFullValueFlow(t.Context(), candidates) }()
	}
	close(release)
	if err := <-first; err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	close(results)
	for err := range results {
		if !errors.Is(err, toolscontract.ErrCapabilityUnavailable) {
			t.Fatalf("coalesced result=%v", err)
		}
	}
	if calls.Load() != 1 || store.publications != 1 {
		t.Fatalf("calls=%d publications=%d", calls.Load(), store.publications)
	}
	if _, err := NewCoordinator(nil, nil); err == nil {
		t.Fatal("missing dependencies accepted")
	}
	if err := c.UpgradeFullValueFlow(nil, candidates); !errors.Is(err, toolscontract.ErrCapabilityUnavailable) {
		t.Fatal(err)
	}
}

// TestNativeEnhancementFactsMerge preserves metadata and complete candidate ownership across calls.
func TestNativeEnhancementFactsMerge(t *testing.T) {
	previous := &graphquery.EnrichedFactSet{Revision: "revision", CandidateKey: "a", GapCodes: []string{"old"}, Nodes: []*basetypes.Node{{ID: "node"}}, Edges: []*basetypes.Edge{{From: "x", To: "y", Kind: basetypes.EdgeValueFlow, Meta: map[string]any{basetypes.MetaCandidate: true}}}}
	incoming := &graphquery.EnrichedFactSet{Revision: "revision", CandidateKey: "b", GapCodes: []string{"new"}, Nodes: []*basetypes.Node{{ID: "next"}}, Edges: []*basetypes.Edge{{From: "x", To: "y", Kind: basetypes.EdgeValueFlow}}}
	merged, err := mergeFacts(previous, incoming)
	if err != nil {
		t.Fatal(err)
	}
	if merged.CandidateKey != "a\x01b" || len(merged.Nodes) != 2 || len(merged.Edges) != 1 || !reflect.DeepEqual(merged.GapCodes, []string{"new", "old"}) {
		t.Fatalf("merged=%+v", merged)
	}
	merged.Nodes[1].ID = "changed"
	if previous.Nodes[0].ID != "node" {
		t.Fatal("merged nodes alias input")
	}
	previous.CandidateKey = ""
	if merged, err := mergeFacts(previous, incoming); err != nil || merged.CandidateKey != "" {
		t.Fatal("unscoped producer gaps became scoped")
	}
	previous.Revision = "other"
	if merged, err := mergeFacts(previous, incoming); err != nil || merged.CandidateKey != "b" {
		t.Fatal("cross-revision facts retained")
	}
}
