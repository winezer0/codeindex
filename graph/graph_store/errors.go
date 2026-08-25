package graph_store

import (
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// ErrBackendUnavailable identifies a graph backend that cannot serve an operation.
var ErrBackendUnavailable = errors.New("backend unavailable")

// ErrProjectionEdgePersistence identifies an attempted query projection write.
var ErrProjectionEdgePersistence = errors.New("query projection edge cannot be persisted")

// ErrNodeIdentityScope identifies a canonical node ID whose scope disagrees with the node record.
var ErrNodeIdentityScope = errors.New("node ID scope does not match node scope")

// ErrNodeIdentityInvalid identifies a node ID that is not in the canonical ToNode format.
var ErrNodeIdentityInvalid = errors.New("node ID is not canonical")

// ErrPersistedNodeOpaque identifies a scoped node ID outside the ToNode namespace.
var ErrPersistedNodeOpaque = errors.New("persisted node ID is opaque")

// ErrPersistedNodeUnresolved identifies an unresolved ID in the persisted node table.
var ErrPersistedNodeUnresolved = errors.New("persisted node ID is unresolved")

// ErrPersistedNodeFields identifies fields that disagree with the canonical node ID.
var ErrPersistedNodeFields = errors.New("persisted node fields do not match node ID")

// ValidateNodeIdentity checks canonical IDs with matching scope when an ID uses the ToNode namespace.
func ValidateNodeIdentity(node *basetypes.Node) error {
	if node == nil || node.ScopeID == "" || node.ID == "" {
		return nil
	}
	if !strings.HasPrefix(node.ID, basetypes.ResolvedNodePrefix) &&
		!strings.HasPrefix(node.ID, basetypes.UnresolvedNodePrefix) {
		return nil
	}
	parsed := basetypes.ParseToNode(node.ID)
	if parsed.ID == "" {
		return fmt.Errorf("%w: id=%q", ErrNodeIdentityInvalid, node.ID)
	}
	if node.ScopeID == "" {
		return nil
	}
	if parsed.ScopeID != node.ScopeID {
		return fmt.Errorf("%w: id=%q node=%q", ErrNodeIdentityScope, parsed.ScopeID, node.ScopeID)
	}
	return nil
}

// ValidatePersistedNode validates a node before it enters a scoped graph store.
func ValidatePersistedNode(node *basetypes.Node) error {
	if node == nil {
		return nil
	}
	if node.ID == "" {
		return fmt.Errorf("%w: empty ID", ErrNodeIdentityInvalid)
	}
	if strings.HasPrefix(node.ID, basetypes.UnresolvedNodePrefix) {
		return fmt.Errorf("%w: id=%q", ErrPersistedNodeUnresolved, node.ID)
	}
	if !strings.HasPrefix(node.ID, basetypes.ResolvedNodePrefix) {
		return fmt.Errorf("%w: id=%q", ErrPersistedNodeOpaque, node.ID)
	}

	parsed := basetypes.ParseToNode(node.ID)
	if parsed.ID == "" || !parsed.IsResolved {
		return fmt.Errorf("%w: id=%q", ErrNodeIdentityInvalid, node.ID)
	}
	if parsed.ScopeID != node.ScopeID {
		return fmt.Errorf("%w: id=%q node=%q", ErrNodeIdentityScope, parsed.ScopeID, node.ScopeID)
	}
	if !persistedNodeFieldsMatch(parsed, node) {
		return fmt.Errorf("%w: id=%q node=%+v parsed=%+v", ErrPersistedNodeFields, node.ID, *node, parsed)
	}
	return nil
}

func persistedNodeFieldsMatch(parsed basetypes.ToNode, node *basetypes.Node) bool {
	// Node has no fields for these ToNode-only extensions. They are valid for
	// edge targets, but cannot identify a persisted Node independently.
	if parsed.Method != "" || parsed.ImportType != "" || parsed.Alias != "" ||
		parsed.Version != "" || parsed.PosIndex != 0 {
		return false
	}
	return parsed.NodeKind == node.Kind && parsed.Name == node.Name &&
		parsed.QualName == node.QualName && parsed.FilePath == node.FilePath &&
		parsed.StartLine == node.StartLine && parsed.StartCol == node.StartCol &&
		parsed.PkgName == node.PkgName && parsed.TypeName == node.TypeName &&
		parsed.Language == node.Language && parsed.Ecosys == node.Ecosys &&
		parsed.ScopeID == node.ScopeID && reflect.DeepEqual(parsed.ArgCount, node.ArgCount)
}

// ValidatePersistedEdges rejects query-only edges at graph mutation boundaries.
func ValidatePersistedEdges(edges []*basetypes.Edge) error {
	for _, edge := range edges {
		if edge != nil && basetypes.IsProjectionEdge(edge.Kind) {
			return fmt.Errorf("%w: %s", ErrProjectionEdgePersistence, edge.Kind)
		}
	}
	return nil
}

// BackendError preserves the backend operation and original cause.
type BackendError struct {
	Backend string
	Op      string
	Err     error
}

func (e *BackendError) Error() string {
	if e == nil {
		return ErrBackendUnavailable.Error()
	}
	if e.Backend == "" && e.Op == "" {
		return fmt.Sprintf("%s: %v", ErrBackendUnavailable, e.Err)
	}
	if e.Backend == "" {
		return fmt.Sprintf("%s: %s: %v", ErrBackendUnavailable, e.Op, e.Err)
	}
	if e.Op == "" {
		return fmt.Sprintf("%s: %s: %v", ErrBackendUnavailable, e.Backend, e.Err)
	}
	return fmt.Sprintf("%s: %s/%s: %v", ErrBackendUnavailable, e.Backend, e.Op, e.Err)
}

func (e *BackendError) Unwrap() error {
	if e == nil {
		return ErrBackendUnavailable
	}
	return errors.Join(ErrBackendUnavailable, e.Err)
}

// WrapBackendError classifies a backend failure without losing its cause.
func WrapBackendError(backend, op string, err error) error {
	if err == nil {
		return nil
	}
	return &BackendError{Backend: backend, Op: op, Err: err}
}
