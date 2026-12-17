// Package indexprogress defines and publishes request-scoped CodeIndex progress events.
package indexprogress

import (
	"context"
	"errors"
	"sync"
	"time"
)

// State identifies an operation lifecycle transition.
type State string

const (
	StateStarted   State = "started"
	StateRunning   State = "running"
	StateCompleted State = "completed"
	StateFailed    State = "failed"
	StateCancelled State = "cancelled"
)

const (
	PhasePreparation = "preparation"
	PhaseDiscovery   = "phase0_pre_scan"
	PhaseContext     = "phase0_prepare"
	PhaseWalk        = "phase1_walk"
	PhaseParse       = "phase1_parse"
	PhaseEnrich      = "phase2_enrich"
	PhaseResolve     = "phase3_resolver"
	PhasePublish     = "publishing"
	PhaseAudit       = "checking"
)

const (
	OperationResolveIndexPath       = "resolve_index_path"
	OperationAcquireIndexSlot       = "acquire_index_slot"
	OperationIndexWorker            = "index_worker_process"
	OperationScanRepositoryLayout   = "scan_repository_layout"
	OperationBuildResolutionReport  = "build_resolution_report"
	OperationValidateIndex          = "validate_existing_index"
	OperationOpenIndex              = "open_index_store"
	OperationProjectIndex           = "prepare_project_index"
	OperationPublishIndex           = "publish_index_file"
	OperationPrepareContext         = "prepare_index_context"
	OperationWalkFiles              = "walk_source_files"
	OperationRegisterScopes         = "register_graph_scopes"
	OperationParseFiles             = "parse_source_files"
	OperationDetachDataflow         = "prepare_existing_dataflow"
	OperationEnrichRoutes           = "enrich_routes"
	OperationEnrichGraph            = "enrich_graph"
	OperationResolveUnresolved      = "resolve_unresolved"
	OperationMaterializeParams      = "materialize_params"
	OperationInferImplements        = "infer_implements"
	OperationBindBareNames          = "bind_bare_names"
	OperationRebindReceivers        = "rebind_receivers"
	OperationSynthesizeCalls        = "synthesize_external_calls"
	OperationResolvePostExternal    = "resolve_post_external_calls"
	OperationRebindReceiverCalls    = "rebind_receiver_calls"
	OperationNormalizeProvenance    = "normalize_external_call_provenance"
	OperationResolvePostRebind      = "resolve_post_rebind"
	OperationResolveBuiltins        = "resolve_language_builtins"
	OperationResolveCrossRepo       = "resolve_cross_repo"
	OperationResolveDynamicDispatch = "resolve_dynamic_dispatch"
	OperationGuardCrossPackage      = "guard_cross_package_calls"
	OperationFinalizeParams         = "materialize_final_params"
	OperationResolvePendingDataflow = "resolve_pending_dataflow"
	OperationResolverPipeline       = "resolver_pipeline"
	OperationPostSemanticResolve    = "resolve_post_semantic_enrichment"
	OperationNormalizePostSemantic  = "normalize_post_semantic_provenance"
	OperationSemantic               = "semantic_enrichment"
	OperationContracts              = "resolve_contracts"
	OperationFinalizeFlow           = "finalize_pending_dataflow"
	OperationCompactDiagnostics     = "compact_value_flow_diagnostics"
	OperationAuditGraph             = "audit_graph_integrity"
	OperationPublishGraph           = "publish_graph_snapshot"
	OperationPersistMetadata        = "persist_index_metadata"
	OperationCheckpoint             = "checkpoint_index_store"
)

const (
	UnitFiles      = "files"
	UnitNodes      = "nodes"
	UnitEdges      = "edges"
	UnitFacts      = "facts"
	UnitOperations = "operations"
)

const defaultProgressInterval = time.Second

// Event describes one execution of a concrete indexing operation.
// A zero Total means the total work is unknown, not zero.
type Event struct {
	Phase     string        `json:"phase"`
	Operation string        `json:"operation"`
	Execution int           `json:"execution"`
	State     State         `json:"state"`
	Completed int           `json:"completed"`
	Total     int           `json:"total"`
	Unit      string        `json:"unit,omitempty"`
	Workers   int           `json:"workers,omitempty"`
	Elapsed   time.Duration `json:"-"`
}

// KnownPhase reports whether phase is part of the stable progress vocabulary.
func KnownPhase(phase string) bool {
	switch phase {
	case PhasePreparation, PhaseDiscovery, PhaseContext, PhaseWalk, PhaseParse, PhaseEnrich,
		PhaseResolve, PhasePublish, PhaseAudit:
		return true
	default:
		return false
	}
}

// KnownState reports whether state is a valid operation lifecycle transition.
func KnownState(state State) bool {
	switch state {
	case StateStarted, StateRunning, StateCompleted, StateFailed, StateCancelled:
		return true
	default:
		return false
	}
}

// KnownOperation reports whether operation is part of the stable operation vocabulary.
func KnownOperation(operation string) bool {
	switch operation {
	case OperationResolveIndexPath, OperationAcquireIndexSlot, OperationIndexWorker, OperationScanRepositoryLayout, OperationBuildResolutionReport,
		OperationValidateIndex, OperationOpenIndex, OperationProjectIndex, OperationPublishIndex,
		OperationPrepareContext, OperationWalkFiles, OperationRegisterScopes, OperationParseFiles,
		OperationDetachDataflow, OperationEnrichRoutes, OperationEnrichGraph, OperationResolveUnresolved,
		OperationMaterializeParams, OperationInferImplements, OperationBindBareNames, OperationRebindReceivers,
		OperationSynthesizeCalls, OperationResolvePostExternal, OperationRebindReceiverCalls,
		OperationNormalizeProvenance, OperationResolvePostRebind, OperationResolveBuiltins,
		OperationResolveCrossRepo, OperationResolveDynamicDispatch, OperationGuardCrossPackage,
		OperationFinalizeParams, OperationResolvePendingDataflow, OperationResolverPipeline,
		OperationPostSemanticResolve, OperationNormalizePostSemantic, OperationSemantic, OperationContracts,
		OperationFinalizeFlow, OperationCompactDiagnostics, OperationAuditGraph, OperationPublishGraph, OperationPersistMetadata,
		OperationCheckpoint:
		return true
	default:
		return false
	}
}

// KnownUnit reports whether unit is part of the stable progress vocabulary; empty means not applicable.
func KnownUnit(unit string) bool {
	switch unit {
	case "", UnitFiles, UnitNodes, UnitEdges, UnitFacts, UnitOperations:
		return true
	default:
		return false
	}
}

// Publisher assigns per-operation execution numbers and serializes callbacks.
// The callback runs synchronously and must not re-enter this Publisher.
type Publisher struct {
	mu        sync.Mutex
	emit      func(Event)
	interval  time.Duration
	execution map[string]int
}

// Operation tracks the lifecycle and progress of one Publisher operation.
type Operation struct {
	publisher           *Publisher
	event               Event
	started             time.Time
	lastSent            time.Time
	finished            bool
	heartbeat           *time.Timer
	heartbeatGeneration uint64
}

// NewPublisher creates a synchronous, rate-limited progress publisher.
func NewPublisher(emit func(Event)) *Publisher {
	if emit == nil {
		return nil
	}
	return &Publisher{emit: emit, interval: defaultProgressInterval, execution: make(map[string]int)}
}

// Start opens a new operation execution and always publishes its start event.
func (publisher *Publisher) Start(phase, operation, unit string, total, workers int) *Operation {
	if publisher == nil {
		return nil
	}
	publisher.mu.Lock()
	defer publisher.mu.Unlock()
	sequence := publisher.execution[operation] + 1
	publisher.execution[operation] = sequence
	now := time.Now()
	progress := &Operation{publisher: publisher, started: now, lastSent: now, event: Event{
		Phase: phase, Operation: operation, Execution: sequence, State: StateStarted,
		Total: total, Unit: unit, Workers: workers,
	}}
	publisher.emit(progress.event)
	progress.resetHeartbeatLocked()
	return progress
}

// Forward emits one already-sequenced event received from an isolated index worker.
func (publisher *Publisher) Forward(event Event) {
	if publisher == nil {
		return
	}
	publisher.mu.Lock()
	defer publisher.mu.Unlock()
	if event.Execution > publisher.execution[event.Operation] {
		publisher.execution[event.Operation] = event.Execution
	}
	publisher.emit(event)
}

// Progress reports a nondecreasing count when it changes and the rate limit allows it.
func (operation *Operation) Progress(completed int) {
	if operation == nil || operation.publisher == nil {
		return
	}
	publisher := operation.publisher
	publisher.mu.Lock()
	defer publisher.mu.Unlock()
	if operation.finished || completed <= operation.event.Completed ||
		(operation.event.Total > 0 && completed >= operation.event.Total) {
		return
	}
	operation.event.Completed = completed
	now := time.Now()
	if now.Sub(operation.lastSent) < publisher.interval {
		return
	}
	operation.event.State = StateRunning
	operation.event.Elapsed = now.Sub(operation.started)
	publisher.emit(operation.event)
	operation.lastSent = now
	operation.resetHeartbeatLocked()
}

// Finish publishes exactly one terminal state, including after the intermediate event limit.
func (operation *Operation) Finish(err error, completed int) {
	if operation == nil || operation.publisher == nil {
		return
	}
	publisher := operation.publisher
	publisher.mu.Lock()
	defer publisher.mu.Unlock()
	if operation.finished {
		return
	}
	operation.finished = true
	if operation.heartbeat != nil {
		operation.heartbeat.Stop()
		operation.heartbeat = nil
	}
	if completed > operation.event.Completed {
		operation.event.Completed = completed
	}
	switch {
	case errors.Is(err, context.Canceled):
		operation.event.State = StateCancelled
	case err != nil:
		operation.event.State = StateFailed
	default:
		operation.event.State = StateCompleted
	}
	operation.event.Elapsed = time.Since(operation.started)
	publisher.emit(operation.event)
}

// resetHeartbeatLocked schedules a bounded elapsed-time refresh for a long-running operation.
// It is called with publisher.mu held; the callback uses the same lock as all other events.
func (operation *Operation) resetHeartbeatLocked() {
	interval := operation.publisher.interval
	if operation.finished || interval <= 0 {
		return
	}
	if operation.heartbeat != nil {
		operation.heartbeat.Stop()
	}
	operation.heartbeatGeneration++
	generation := operation.heartbeatGeneration
	operation.heartbeat = time.AfterFunc(interval, func() { operation.publishHeartbeat(generation) })
}

func (operation *Operation) publishHeartbeat(generation uint64) {
	publisher := operation.publisher
	publisher.mu.Lock()
	defer publisher.mu.Unlock()
	if operation.finished || generation != operation.heartbeatGeneration {
		return
	}
	now := time.Now()
	if sinceLast := now.Sub(operation.lastSent); sinceLast < publisher.interval {
		operation.heartbeat = time.AfterFunc(publisher.interval-sinceLast, func() { operation.publishHeartbeat(generation) })
		return
	}
	operation.event.State = StateRunning
	operation.event.Elapsed = now.Sub(operation.started)
	publisher.emit(operation.event)
	operation.lastSent = now
	operation.resetHeartbeatLocked()
}
