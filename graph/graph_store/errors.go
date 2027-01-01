package graph_store

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/callable"
	"github.com/winezer0/parser/modelutils/edgevalidation"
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

// ErrNativeNodeCollision identifies a short node ID already used for a different identity.
var ErrNativeNodeCollision = errors.New("native node ID collision")

// ErrPersistedAccessScope identifies an invalid persisted access-boundary payload.
var ErrPersistedAccessScope = errors.New("persisted access scope is invalid")

// ErrPersistedExternalQualName identifies an external synthetic node whose
// structured identity is sufficient to derive a qualified name but lacks one.
var ErrPersistedExternalQualName = errors.New("persisted external node qualified name is missing")

// ErrPersistedEdgeEndpoint identifies an edge endpoint that is not canonical
// for a scoped graph write.
var ErrPersistedEdgeEndpoint = errors.New("persisted edge endpoint is not canonical")

// ErrEdgeOriginMissing identifies an edge returned without provenance.
var ErrEdgeOriginMissing = errors.New("edge origin is missing")

// ErrConflictingBindingOwners identifies a binding with multiple structural owners.
var ErrConflictingBindingOwners = errors.New("binding has conflicting owners")

// ErrInvalidBindingOwnership identifies a malformed structural ownership edge.
var ErrInvalidBindingOwnership = errors.New("binding ownership edge is invalid")

// BindingOwnerConflictError describes every conflicting owner of a binding.
type BindingOwnerConflictError struct {
	BindingID string
	Owners    []string
}

// Error returns a deterministic description of the ownership conflict.
func (e *BindingOwnerConflictError) Error() string {
	if e == nil {
		return ErrConflictingBindingOwners.Error()
	}
	return fmt.Sprintf("%s: binding=%q owners=%v", ErrConflictingBindingOwners, e.BindingID, e.Owners)
}

// Unwrap classifies the conflict while preserving its structured details.
func (e *BindingOwnerConflictError) Unwrap() error {
	return ErrConflictingBindingOwners
}

// ValidateNodeIdentity verifies native identities from structured fields and checks legacy scopes.
func ValidateNodeIdentity(node *basetypes.Node) error {
	if node == nil || node.ScopeID == "" || node.ID == "" {
		return nil
	}
	if _, err := basetypes.ParseNativeID(node.ID); err == nil {
		if !node.HasNativeIdentity() {
			return fmt.Errorf("%w: native id=%q", ErrNodeIdentityInvalid, node.ID)
		}
		return nil
	}
	if !strings.HasPrefix(node.ID, basetypes.ResolvedNodePrefix) &&
		!strings.HasPrefix(node.ID, basetypes.UnresolvedNodePrefix) {
		return nil
	}
	parsed := basetypes.ToNodeFromID(node.ID)
	if parsed.ID == "" {
		return fmt.Errorf("%w: id=%q", ErrNodeIdentityInvalid, node.ID)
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
	if err := NormalizePersistedAccessScopes(node); err != nil {
		return err
	}
	if err := ValidateExternalNodeQualName(node); err != nil {
		return err
	}
	if node.ID == "" {
		return fmt.Errorf("%w: empty ID", ErrNodeIdentityInvalid)
	}
	if node.ScopeID == "" {
		if _, err := basetypes.ParseNativeID(node.ID); err == nil {
			return fmt.Errorf("%w: scope ID is required", ErrPersistedNodeFields)
		}
	}
	if IsScopedNativeNode(node) {
		basetypes.NormalizeNodeLocation(node)
		if !node.HasNativeIdentity() {
			return fmt.Errorf("%w: native id=%q", ErrPersistedNodeFields, node.ID)
		}
		return nil
	}
	if strings.HasPrefix(node.ID, basetypes.UnresolvedNodePrefix) {
		return fmt.Errorf("%w: id=%q", ErrPersistedNodeUnresolved, node.ID)
	}
	if !strings.HasPrefix(node.ID, basetypes.ResolvedNodePrefix) {
		return fmt.Errorf("%w: id=%q", ErrPersistedNodeOpaque, node.ID)
	}
	parsed := basetypes.ToNodeFromID(node.ID)
	if parsed.ID == "" || !parsed.IsResolved {
		return fmt.Errorf("%w: id=%q", ErrNodeIdentityInvalid, node.ID)
	}
	if parsed.ScopeID != node.ScopeID {
		return fmt.Errorf("%w: id=%q node=%q", ErrNodeIdentityScope, parsed.ScopeID, node.ScopeID)
	}
	if !parsed.SameNodeIdentity(node.IdentityTarget()) {
		return fmt.Errorf("%w: id=%q node=%+v parsed=%+v", ErrPersistedNodeFields, node.ID, *node, parsed)
	}
	if node.ScopeID == "" {
		return fmt.Errorf("%w: scope ID is required", ErrPersistedNodeFields)
	}
	return nil
}

// NormalizePersistedAccessScopes normalizes and validates indexer-owned boundary facts.
func NormalizePersistedAccessScopes(node *basetypes.Node) error {
	if node == nil {
		return nil
	}
	// Nodes without declaration or container restrictions have a complete,
	// empty access contract. This is canonical materialization, not a fallback
	// for partially parsed boundary facts.
	if node.AccessScopeState == "" && len(node.AccessScopes) == 0 {
		node.AccessScopeState = basetypes.AccessScopeStateComplete
	}
	if err := callable.NormalizeAccessScopes(node); err != nil {
		return fmt.Errorf("%w: %w", ErrPersistedAccessScope, err)
	}
	if err := callable.ValidateIndexedAccessScopes(node); err != nil {
		return fmt.Errorf("%w: %w", ErrPersistedAccessScope, err)
	}
	return nil
}

// ValidateExternalNodeQualName rejects a derivable external identity without
// requiring the graph to use scoped canonical IDs.
func ValidateExternalNodeQualName(node *basetypes.Node) error {
	if !externalNodeRequiresQualName(node) || node.QualName != "" {
		return nil
	}
	return fmt.Errorf("%w: kind=%q package=%q name=%q", ErrPersistedExternalQualName, node.Kind, node.PkgName, node.Name)
}

func externalNodeRequiresQualName(node *basetypes.Node) bool {
	if node == nil || node.DeclarationOrigin != basetypes.DeclarationSynthetic || node.ResolutionState != basetypes.ResolutionExternal || node.PkgName == "" || node.Name == "" {
		return false
	}
	return node.Kind != ""
}

// ValidatePersistedEdges rejects query-only edges at graph mutation boundaries.
func ValidatePersistedEdges(edges []*basetypes.Edge) error {
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		if basetypes.IsProjectionEdge(edge.Kind) {
			return fmt.Errorf("%w: %s", ErrProjectionEdgePersistence, edge.Kind)
		}
		if edge.Meta != nil && edge.Meta[basetypes.MetaQueryCandidateBranch] == true {
			return fmt.Errorf("%w: query candidate branch", ErrProjectionEdgePersistence)
		}
		if edge.SyntheticTarget != nil {
			return fmt.Errorf("%w: synthetic target was not materialized: %q", ErrPersistedEdgeEndpoint, edge.To)
		}
		if edge.UnresolvedTarget != nil && edge.UnresolvedTarget.ID == edge.To {
			if err := edge.ValidateUnresolvedTarget(); err != nil {
				return fmt.Errorf("%w: %w", ErrPersistedEdgeEndpoint, err)
			}
		}
	}
	return nil
}

// ValidateScopedPersistedEdges enforces the final scoped endpoint contract.
// Unresolved identities are targets only; a source must always be a real node.
func ValidateScopedPersistedEdges(edges []*basetypes.Edge) error {
	if err := ValidatePersistedEdges(edges); err != nil {
		return err
	}
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		if edge.UnresolvedSource != nil || !isMaterializedEndpointID(edge.From) {
			return fmt.Errorf("%w: kind=%s from=%q", ErrPersistedEdgeEndpoint, edge.Kind, edge.From)
		}
		if !edge.HasUnresolvedTarget() && !isMaterializedEndpointID(edge.To) {
			return fmt.Errorf("%w: to=%q", ErrPersistedEdgeEndpoint, edge.To)
		}
	}
	return nil
}

type endpointClass uint8

const (
	endpointInvalid endpointClass = iota
	endpointResolved
	endpointUnresolved
)

// endpointClasses belongs to one validation call and retains no graph state.
type endpointClasses map[string]endpointClass

// isMaterializedEndpointID checks whether an ID can identify a persisted node.
// Scoped endpoint validation also checks that the node exists.
func isMaterializedEndpointID(id string) bool {
	_, err := basetypes.ParseNativeID(id)
	return err == nil || basetypes.IsResolvedTarget(id)
}

// classify decodes each full identity at most once within this validation call.
func (classes endpointClasses) classify(id string) endpointClass {
	if class, exists := classes[id]; exists {
		return class
	}
	target := basetypes.ToNodeFromID(id)
	class := endpointInvalid
	if target.ID != "" {
		class = endpointUnresolved
		if target.IsResolved {
			class = endpointResolved
		}
	} else if _, err := basetypes.ParseNativeID(id); err == nil {
		class = endpointResolved
	}
	classes[id] = class
	return class
}

// classifyTarget recognizes attached unresolved facts without treating that ID as a real node.
func (classes endpointClasses) classifyTarget(edge *basetypes.Edge) endpointClass {
	if target := edge.UnresolvedTarget; target != nil && target.ID == edge.To && !target.IsResolved {
		return endpointUnresolved
	}
	return classes.classify(edge.To)
}

// validateScopedPersistedEdges reuses classifications for the following existence pass.
// The standalone validator keeps its direct path to avoid cache cost for unique IDs.
func validateScopedPersistedEdges(edges []*basetypes.Edge, classes endpointClasses) error {
	if err := ValidatePersistedEdges(edges); err != nil {
		return err
	}
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		if edge.UnresolvedSource != nil || edge.From == "" || classes.classify(edge.From) != endpointResolved {
			return fmt.Errorf("%w: kind=%s from=%q", ErrPersistedEdgeEndpoint, edge.Kind, edge.From)
		}
		if edge.To == "" || classes.classifyTarget(edge) == endpointInvalid {
			return fmt.Errorf("%w: to=%q", ErrPersistedEdgeEndpoint, edge.To)
		}
	}
	return nil
}

// ValidateScopedEdgeEndpoints verifies that every canonical endpoint in a
// scoped edge set has a corresponding persisted or same-batch node.
func ValidateScopedEdgeEndpoints(nodes map[string]*basetypes.Node, edges []*basetypes.Edge) error {
	classes := make(endpointClasses)
	if err := validateScopedPersistedEdges(edges, classes); err != nil {
		return err
	}
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		if err := validateScopedEdgeNodeExistence(nodes, edge, classes); err != nil {
			return err
		}
	}
	return nil
}

// scopedEdgeEndpointValidator reuses identity classifications for one graph audit.
type scopedEdgeEndpointValidator struct {
	nodes   map[string]*basetypes.Node
	classes endpointClasses
}

func newScopedEdgeEndpointValidator(nodes map[string]*basetypes.Node) *scopedEdgeEndpointValidator {
	return &scopedEdgeEndpointValidator{nodes: nodes, classes: make(endpointClasses)}
}

func (validator *scopedEdgeEndpointValidator) validate(edge *basetypes.Edge) error {
	if edge == nil {
		return nil
	}
	if err := ValidatePersistedEdges([]*basetypes.Edge{edge}); err != nil {
		return err
	}
	if edge.UnresolvedSource != nil || edge.From == "" || validator.classes.classify(edge.From) != endpointResolved {
		return fmt.Errorf("%w: kind=%s from=%q", ErrPersistedEdgeEndpoint, edge.Kind, edge.From)
	}
	if edge.To == "" || validator.classes.classifyTarget(edge) == endpointInvalid {
		return fmt.Errorf("%w: to=%q", ErrPersistedEdgeEndpoint, edge.To)
	}
	return validateScopedEdgeNodeExistence(validator.nodes, edge, validator.classes)
}

func validateScopedEdgeNodeExistence(nodes map[string]*basetypes.Node, edge *basetypes.Edge, classes endpointClasses) error {
	if nodes[edge.From] == nil {
		return fmt.Errorf("%w: kind=%s missing from node %q", ErrPersistedEdgeEndpoint, edge.Kind, edge.From)
	}
	if classes.classifyTarget(edge) == endpointUnresolved {
		if target := nodes[edge.To]; target != nil && IsScopedNativeNode(target) {
			return fmt.Errorf("%w: virtual target matches persisted node %q", ErrNativeNodeCollision, edge.To)
		}
		return nil
	}
	if nodes[edge.To] != nil {
		return nil
	}
	parsed := basetypes.ToNodeFromID(edge.To)
	candidates := make([]string, 0, 2)
	for id, node := range nodes {
		if node != nil && node.Kind == parsed.NodeKind && node.Name == parsed.SymbolName() && node.FilePath == parsed.FilePath {
			candidates = append(candidates, id)
		}
	}
	return fmt.Errorf("%w: kind=%s from=%q missing to node %q candidates=%v", ErrPersistedEdgeEndpoint, edge.Kind, edge.From, edge.To, candidates)
}

// ValidateFinalGraphSnapshot validates every persisted node and endpoint.
// It never accepts an unscoped graph with opaque IDs at a final audit boundary.
func ValidateFinalGraphSnapshot(nodes []*basetypes.Node, edges []*basetypes.Edge) error {
	nodeSet := make(map[string]*basetypes.Node, len(nodes))
	for i, node := range nodes {
		if node == nil {
			continue
		}
		if err := ValidatePersistedNode(node); err != nil {
			return fmt.Errorf("node %d: %w", i, err)
		}
		if err := CheckNativeNodeReplacement(nodeSet[node.ID], node); err != nil {
			return fmt.Errorf("node %d: %w", i, err)
		}
		nodeSet[node.ID] = node
	}
	if err := ValidateScopedEdgeEndpoints(nodeSet, edges); err != nil {
		return err
	}
	return validateBindingOwnership(nodeSet, edges)
}

type bindingOwnershipRecord struct {
	from       string
	to         string
	kind       basetypes.EdgeKind
	sourceFile string
	line       int
	sourceCol  int
}

type bindingOwnershipValidator struct {
	nodes  map[string]*basetypes.Node
	owners map[string]map[string]struct{}
}

func newBindingOwnershipValidator(nodes map[string]*basetypes.Node) *bindingOwnershipValidator {
	return &bindingOwnershipValidator{nodes: nodes, owners: make(map[string]map[string]struct{})}
}

func (validator *bindingOwnershipValidator) add(edge *basetypes.Edge) error {
	if edge == nil {
		return nil
	}
	return validator.addRecord(bindingOwnershipRecord{
		from: edge.From, to: edge.To, kind: edge.Kind,
		sourceFile: edge.SourceFile, line: edge.Line, sourceCol: edge.SourceCol,
	})
}

func (validator *bindingOwnershipValidator) addRecord(record bindingOwnershipRecord) error {
	if record.kind != basetypes.EdgeMemberOf && record.kind != basetypes.EdgeParamOf {
		return nil
	}
	node := validator.nodes[record.from]
	if node == nil || (node.Kind != basetypes.KindLocal && node.Kind != basetypes.KindParam) {
		return nil
	}
	if record.to == "" {
		return fmt.Errorf("%w: binding=%q empty owner", ErrInvalidBindingOwnership, record.from)
	}
	edge := basetypes.Edge{
		From: record.from, To: record.to, Kind: record.kind,
		SourceFile: record.sourceFile, Line: record.line, SourceCol: record.sourceCol,
	}
	owner := validator.nodes[record.to]
	if owner == nil {
		return fmt.Errorf("%w: binding=%q missing owner %q", ErrInvalidBindingOwnership, record.from, record.to)
	}
	if err := edgevalidation.ValidateEndpointKinds(&edge, node.Kind, owner.Kind); err != nil {
		return fmt.Errorf("%w: binding=%q: %v", ErrInvalidBindingOwnership, record.from, err)
	}
	if validator.owners[record.from] == nil {
		validator.owners[record.from] = make(map[string]struct{})
	}
	validator.owners[record.from][record.to] = struct{}{}
	return nil
}

func (validator *bindingOwnershipValidator) finish() error {
	bindingIDs := make([]string, 0, len(validator.owners))
	for bindingID := range validator.owners {
		bindingIDs = append(bindingIDs, bindingID)
	}
	sort.Strings(bindingIDs)
	for _, bindingID := range bindingIDs {
		ownerSet := validator.owners[bindingID]
		if len(ownerSet) <= 1 {
			continue
		}
		values := make([]string, 0, len(ownerSet))
		for owner := range ownerSet {
			values = append(values, owner)
		}
		sort.Strings(values)
		return &BindingOwnerConflictError{BindingID: bindingID, Owners: values}
	}
	return nil
}

func validateBindingOwnership(nodes map[string]*basetypes.Node, edges []*basetypes.Edge) error {
	validator := newBindingOwnershipValidator(nodes)
	for _, edge := range edges {
		if err := validator.add(edge); err != nil {
			return err
		}
	}
	return validator.finish()
}

func validateBindingOwnershipRecords(nodes map[string]*basetypes.Node, records []bindingOwnershipRecord) error {
	validator := newBindingOwnershipValidator(nodes)
	for _, record := range records {
		if err := validator.addRecord(record); err != nil {
			return err
		}
	}
	return validator.finish()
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
