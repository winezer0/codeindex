// Package chainfuncsflow projects supplied query facts without reading a graph or source files.
package chainfuncsflow

import (
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/winezer0/parser/contenthash"
)

// Position uses 1-based lines and UTF-8 byte columns; zero means unknown.
type Position struct {
	File   string
	Line   int
	Column int
}

// Function identifies one concrete definition, including closures and receiver types.
// ID must be the authoritative scoped definition ID, never a name or body-text hash.
type Function struct {
	ID       string
	Name     string
	Position Position
}

// Node retains original identity and its explicitly established owning function.
type Node struct {
	ID       string
	Name     string
	Position Position
	Owner    Function
}

// Transition distinguishes body-local data movement from entering or leaving a function.
type Transition string

const (
	TransitionLocal       Transition = "local"
	TransitionCall        Transition = "call"
	TransitionSpawn       Transition = "spawn"
	TransitionAwait       Transition = "await"
	TransitionAwaitReturn Transition = "await_return"
	TransitionAsyncCall   Transition = "async_call"
	TransitionReturn      Transition = "return"
)

// Edge carries a complete, occurrence-sensitive evidence identity supplied by the caller.
// ProjectionIdentity may identify a proven synthetic hop without an occurrence position.
// It is only valid for function projection and never substitutes for exact evidence.
// Transition must be explicit; a self-call must not be marked local.
type Edge struct {
	Identity           string
	ProjectionIdentity string
	Transition         Transition
}

// Chain contains facts from a single query result. EndpointAPI is a canonical target identity.
type Chain struct {
	Nodes       []Node
	Edges       []Edge
	EndpointAPI string
}

// Flow contains ordered concrete function occurrences, preserving recursion and re-entry.
type Flow struct {
	Functions   []Function
	Transitions []Transition
	EndpointAPI string
}

// ExactKey identifies the original ordered nodes and full edge occurrences without normalization.
// Missing positions or identities disable deduplication instead of collapsing unknown results.
func ExactKey(chain Chain) string {
	if chainFailure(chain, false) != "" || chain.EndpointAPI == "" || !validPosition(chain.Nodes[0].Position) || !validPosition(chain.Nodes[len(chain.Nodes)-1].Position) {
		return ""
	}
	parts := []string{chain.EndpointAPI, positionKey(chain.Nodes[0].Position), positionKey(chain.Nodes[len(chain.Nodes)-1].Position)}
	for _, node := range chain.Nodes {
		parts = append(parts, node.ID)
	}
	parts = append(parts, "") // Separate the node sequence from the edge sequence.
	for _, edge := range chain.Edges {
		parts = append(parts, edge.Identity)
	}
	return identity(parts)
}

// Project collapses local data nodes while preserving calls, asynchronous entries, returns and recursion.
// Ambiguous ownership or transitions fail closed; no caller-owned slice is modified.
func Project(chain Chain) (Flow, bool) {
	flow, reason := project(chain)
	return flow, reason == ""
}

// project shares projection and diagnostic decisions without changing evidence.
func project(chain Chain) (Flow, ProjectionFailure) {
	if reason := chainFailure(chain, true); reason != "" {
		return Flow{}, reason
	}
	flow := Flow{EndpointAPI: chain.EndpointAPI}
	for index, node := range chain.Nodes {
		if node.Owner.ID == "" {
			return Flow{}, FailureOwnerMissing
		}
		if !validPosition(node.Owner.Position) {
			return Flow{}, FailurePositionMissing
		}
		if index == 0 {
			flow.Functions = append(flow.Functions, node.Owner)
			continue
		}
		if !appendTransition(&flow, chain.Edges[index-1], node.Owner) {
			return Flow{}, FailureTransitionUnknown
		}
	}
	return flow, ""
}

// appendTransition retains every explicit entry or return, including consecutive identical functions.
func appendTransition(flow *Flow, edge Edge, owner Function) bool {
	previous := flow.Functions[len(flow.Functions)-1]
	switch edge.Transition {
	case TransitionLocal:
		return functionKey(previous) == functionKey(owner)
	case TransitionCall, TransitionSpawn, TransitionAwait, TransitionAwaitReturn, TransitionAsyncCall, TransitionReturn:
		flow.Functions = append(flow.Functions, owner)
		flow.Transitions = append(flow.Transitions, edge.Transition)
		return true
	default:
		return false
	}
}

// Key identifies ordered concrete function flow, optionally including its target API.
// Function-flow query deduplication includes the API; explicit nearby-line reconciliation
// may omit it while separately requiring the same source and a bounded concrete sink function.
func (flow Flow) Key(includeEndpoint bool) string {
	if len(flow.Functions) == 0 || len(flow.Transitions) != len(flow.Functions)-1 {
		return ""
	}
	parts := make([]string, 0, len(flow.Functions)*2+1)
	for index, function := range flow.Functions {
		if !validFunction(function) {
			return ""
		}
		parts = append(parts, functionKey(function))
		if index > 0 {
			transition := flow.Transitions[index-1]
			if transition != TransitionCall && transition != TransitionSpawn && transition != TransitionAwait && transition != TransitionAwaitReturn && transition != TransitionAsyncCall && transition != TransitionReturn {
				return ""
			}
			parts = append(parts, string(transition))
		}
	}
	if includeEndpoint {
		if flow.EndpointAPI == "" {
			return ""
		}
		parts = append(parts, flow.EndpointAPI)
	}
	return identity(parts)
}

// Description renders original chain sites, retaining function or field names for display only.
// Descriptions are intentionally lossy and must never be used as deduplication identities.
func Description(chain Chain) string {
	var parts []string
	for _, node := range chain.Nodes {
		if node.Position.File == "" || node.Position.Line <= 0 {
			return ""
		}
		part := fmt.Sprintf("%s:%d:%s", node.Position.File, node.Position.Line, node.Name)
		if len(parts) == 0 || parts[len(parts)-1] != part {
			parts = append(parts, part)
		}
	}
	return strings.Join(parts, " → ")
}

// validPosition requires a real source coordinate without clamping unknown values.
func validPosition(position Position) bool {
	return position.File != "" && position.Line > 0 && position.Column > 0
}

// validFunction requires an authoritative definition and its concrete source position.
func validFunction(function Function) bool {
	return function.ID != "" && validPosition(function.Position)
}

// positionKey encodes unambiguous source coordinates without normalizing caller identities.
func positionKey(position Position) string {
	return fmt.Sprintf("%d:%s:%d:%d", len(position.File), position.File, position.Line, position.Column)
}

// functionKey keeps exact scoped definitions distinct even when display names coincide.
func functionKey(function Function) string {
	return fmt.Sprintf("%d:%s:%s", len(function.ID), function.ID, positionKey(function.Position))
}

// identity length-prefixes every part and retains the full content digest.
func identity(parts []string) string {
	digest := contenthash.New()
	for _, part := range parts {
		fmt.Fprintf(digest, "%d:%s", len(part), part)
	}
	return hex.EncodeToString(digest.Sum(nil))
}
