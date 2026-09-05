// Package resolver — concurrency safety annotation module.
package concurrency

import (
	"context"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// Concurrency safety auto-detection module.
// Core purpose: based on the built code relation graph, automatically analyze concurrency characteristics
// of code nodes, identify lock protection and async cross-thread/coroutine execution scenarios,
// and output standardized concurrency annotations for code navigation, call chain analysis,
// change risk assessment, concurrency safety detection, and other upper-layer capabilities.
// ConcurrencyAnnotation represents a concurrency characteristic annotation.
// Used to mark two lightweight, high-value concurrency-related features of a code symbol,
// often returned alongside caller information in code navigation queries.
// Both boolean flags default to false; the corresponding reason fields are only populated when the flag is true.
// A zero-value struct can be attached directly to data, and fields can be omitted on return to reduce payload size.
type ConcurrencyAnnotation struct {
	// SyncGuarded indicates whether the current symbol is protected by a synchronization lock.
	// Applicable scenarios: methods, closures attached to the method's owning type, where the
	// receiver/parent type contains a lock field.
	// Common lock types: Go sync.Mutex/sync.RWMutex, Rust Mutex/RwLock, Java ReentrantLock, C# SemaphoreSlim.
	// Calls originating from within such lock-holding types are presumed to be within the lock's
	// protection scope, used to determine whether code modifications are concurrency-safe.
	SyncGuarded    bool   `json:"sync_guarded,omitempty"`
	SyncGuardedWhy string `json:"sync_guarded_why,omitempty"`
	// CrossConcurrent indicates whether the current symbol executes across a concurrency boundary.
	// Determination basis: presence of EdgeSpawns derivative/launch relationship edges.
	// Corresponding language scenarios: Go goroutines, JS/TS async Promise/Worker,
	// Python threads/async functions, Rust spawned threads, etc.
	// All calls within this symbol run in a different coroutine/thread than the original code.
	CrossConcurrent    bool   `json:"cross_concurrent,omitempty"`
	CrossConcurrentWhy string `json:"cross_concurrent_why,omitempty"`
}

// Any checks whether any concurrency flag is enabled.
// Callers use this method to determine whether the annotation has valid content,
// and decide whether to attach or serialize the struct.
func (c ConcurrencyAnnotation) Any() bool {
	return c.SyncGuarded || c.CrossConcurrent
}

// ClassifyConcurrency parses and generates concurrency safety annotations for code nodes.
// This method is built on the unified Reader interface and natively adapts to both the base code graph
// and session temporary views without modification.
// It does not depend on the code parser, fully reusing underlying data produced by existing extractors:
//
//  1. EdgeMemberOf: associates methods/fields/closures with their parent type or enclosing function.
//  2. EdgeSpawns: associates callers with asynchronously launched functions/closures
//     (goroutines, async tasks, Promises, thread pools, etc.).
//  3. Field nodes store original declaration type text via Meta[basetypes.MetaFieldType].
//
// Language support notes:
//   - sync_guarded (lock protection flag): relies on field nodes with type information.
//     Go, Rust, Java, C# generate field nodes with field types, enabling detection of locks held
//     by receiver types. TypeScript and PHP treat class properties as plain variables without field
//     type information. Python does not generate standalone nodes for instance attributes.
//     These three language categories do not produce this flag and remain at default false
//     without speculative inference.
//   - cross_concurrent (cross-concurrency boundary flag): relies solely on EdgeSpawns relationship edges.
//     All languages that produce this edge type are supported: Go has full support;
//     TS, Python, Rust, Kotlin, C# support identified async launch scenarios.
//
// Rule: when a node does not exist or cannot be found, returns a zero-value annotation directly.
func ClassifyConcurrency(ctx context.Context, r graph_store.ContextReader, nodeID string) (ConcurrencyAnnotation, error) {
	var ann ConcurrencyAnnotation
	if err := ctx.Err(); err != nil {
		return ann, err
	}
	node, err := r.GetNodeContext(ctx, nodeID)
	if err != nil {
		return ann, err
	}
	if r == nil || node == nil {
		return ann, nil
	}
	if why, err := spawnedAsConcurrent(ctx, r, nodeID); err != nil {
		return ann, err
	} else if why != "" {
		ann.CrossConcurrent = true
		ann.CrossConcurrentWhy = why
	}
	if field, typeName, err := receiverLockField(ctx, r, node); err != nil {
		return ann, err
	} else if field != "" {
		ann.SyncGuarded = true
		ann.SyncGuardedWhy = "receiver type " + typeName +
			" holds a lock (" + field + "); calls from here are presumptively lock-protected"
	}
	return ann, nil
}

// spawnedAsConcurrent checks whether the current node is launched asynchronously.
// If at least one EdgeSpawns inbound edge exists, returns a human-readable description;
// otherwise returns an empty string.
// Prioritizes extracting the launch type (goroutine/async task/Promise/worker pool) from
// relationship edge metadata and generates the corresponding description.
func spawnedAsConcurrent(ctx context.Context, r graph_store.ContextReader, nodeID string) (string, error) {
	edges, err := graph_store.ReadInEdgesStrict(ctx, r, nodeID)
	if err != nil {
		return "", err
	}
	for _, e := range edges {
		if e.Kind != basetypes.EdgeSpawns {
			continue
		}
		mode, _ := e.Meta[basetypes.MetaMode].(string)
		switch mode {
		case "goroutine":
			return "launched as a goroutine — runs on a different goroutine than its caller", nil
		case "async":
			return "launched as an async task — runs off the caller's synchronous path", nil
		case "promise":
			return "launched inside a promise — runs off the caller's synchronous path", nil
		case "worker_pool":
			return "dispatched to a worker pool — runs on a pool thread, not the caller's", nil
		default:
			return "launched across a concurrency boundary (spawned), not called synchronously", nil
		}
	}
	return "", nil
}

// receiverLockField finds the receiver/parent type that a method/closure belongs to,
// and returns the first lock-type field name and type name under that type.
// If the current node is not a method, the receiver type cannot be resolved,
// or the type has no lock fields, uniformly returns ("", "").
func receiverLockField(ctx context.Context, r graph_store.ContextReader, n *basetypes.Node) (field, typeName string, err error) {
	if n == nil || (n.Kind != basetypes.KindMethod && n.Kind != basetypes.KindClosure) {
		return "", "", nil
	}
	// Find the owning subject via EdgeMemberOf ownership relationship.
	// A closure's direct ownership is typically the enclosing function; this method performs
	// an extra hop to ensure closures defined inside a method can still resolve to that
	// method's receiver type.
	typeNode, err := receiverTypeOf(ctx, r, n)
	if err != nil {
		return "", "", err
	}
	if typeNode == nil {
		return "", "", nil
	}
	// Iterate over all inbound ownership edges of the target type, filtering its subordinate fields.
	edges, err := graph_store.ReadInEdgesStrict(ctx, r, typeNode.ID)
	if err != nil {
		return "", "", err
	}
	for _, e := range edges {
		if e.Kind != basetypes.EdgeMemberOf {
			continue
		}
		fn, err := r.GetNodeContext(ctx, e.From)
		if err != nil {
			return "", "", err
		}
		if fn == nil || fn.Kind != basetypes.KindField {
			continue
		}
		ft, _ := fn.Meta[basetypes.MetaFieldType].(string)
		if isLockTypeName(ft) {
			return fn.Name, typeNode.Name, nil
		}
	}
	return "", "", nil
}

// receiverTypeOf resolves the type/interface node that a method or closure belongs to.
// Regular methods: directly associated with their own receiver type via EdgeMemberOf.
// Closures: first finds the enclosing function/method; if the enclosing scope is a method,
// jumps up one more level of ownership to ensure closures defined inside a method can also
// trace back to that method's receiver type.
// Performs at most two hops of lookup; returns nil if no type/interface node is found.
func receiverTypeOf(ctx context.Context, r graph_store.ContextReader, n *basetypes.Node) (*basetypes.Node, error) {
	edges, err := graph_store.ReadOutEdgesStrict(ctx, r, n.ID)
	if err != nil {
		return nil, err
	}
	for _, e := range edges {
		if e.Kind != basetypes.EdgeMemberOf {
			continue
		}
		owner, err := r.GetNodeContext(ctx, e.To)
		if err != nil {
			return nil, err
		}
		if owner == nil {
			continue
		}
		if owner.Kind == basetypes.KindType || owner.Kind == basetypes.KindInterface {
			return owner, nil
		}
		// Closure → enclosing method → receiver type (second hop).
		if n.Kind == basetypes.KindClosure && owner.Kind == basetypes.KindMethod {
			edges2, err := graph_store.ReadOutEdgesStrict(ctx, r, owner.ID)
			if err != nil {
				return nil, err
			}
			for _, e2 := range edges2 {
				if e2.Kind != basetypes.EdgeMemberOf {
					continue
				}
				t, err := r.GetNodeContext(ctx, e2.To)
				if err != nil {
					return nil, err
				}
				if t != nil && (t.Kind == basetypes.KindType || t.Kind == basetypes.KindInterface) {
					return t, nil
				}
			}
		}
	}
	return nil, nil
}

// isLockTypeName checks whether a field type string is a mutex-style synchronization primitive.
// Matching rule: only recognizes the trailing base type name, automatically accommodating
// package/module namespace prefixes and single-level pointer/reference symbols.
// Supports Go, Rust, Java, C# and other languages; only effective for languages that produce
// field nodes with type information.
func isLockTypeName(fieldType string) bool {
	t := strings.TrimSpace(fieldType)
	if t == "" {
		return false
	}
	t = strings.TrimPrefix(t, "*") // Go pointer-to-mutex
	t = strings.TrimPrefix(t, "&") // Rust reference
	// Drop a generic parameter list — Rust's Mutex<T> / RwLock<T>,
	// C#'s lock wrappers — so the bare type name is what we test.
	if i := strings.IndexByte(t, '<'); i >= 0 {
		t = t[:i]
	}
	// Reduce a qualified path to its trailing segment.
	for _, sep := range []string{"::", "."} {
		if i := strings.LastIndex(t, sep); i >= 0 {
			t = t[i+len(sep):]
		}
	}
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "mutex", "rwmutex", // Go sync.Mutex / sync.RWMutex
		"rwlock",                 // Rust std::sync::RwLock
		"reentrantlock",          // Java ReentrantLock
		"reentrantreadwritelock", // Java ReentrantReadWriteLock
		"readwritelock", "lock",  // Java Lock / ReadWriteLock interfaces
		"semaphore",            // Java / C# Semaphore
		"semaphoreslim",        // C# SemaphoreSlim
		"readerwriterlockslim", // C# ReaderWriterLockSlim
		"spinlock":             // Rust spin::Mutex-style / C# SpinLock
		return true
	}
	return false
}
