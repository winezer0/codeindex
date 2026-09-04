// Migrated declarations: api_catalog.go, candidate_meta.go, dynamic_dispatch.go, graph_path.go, id_helpers.go, method_set.go, receiver_builtin.go, receiver_matching.go, receiver_scope.go, resolve.go, resolve_alias.go, resolve_external.go, resolve_factory_receiver.go, resolve_from.go, resolve_name.go, resolve_receiver.go, resolve_reexports.go, resolver.go, synthetic_unresolved.go, type_relations.go, upgrade_weak_origins.go.
package calltarget

import (
	"context"
	"path"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/codeindex/resolver/callfilter"
	"github.com/winezer0/codeindex/resolver/passes"
	"github.com/winezer0/parser/basetypes"
)

func reexportMatchesName(edge *basetypes.Edge, exported string) bool {
	if edge == nil {
		return false
	}
	alias := strings.TrimSpace(edge.Alias)
	return alias == "*" || alias == exported
}
func (r *Resolver) ensureCallFilter() (*callfilter.Filter, error) {
	if r.callFilter != nil || r.callFilterErr != nil {
		return r.callFilter, r.callFilterErr
	}
	r.callFilter, r.callFilterErr = callfilter.LoadEmbedded()
	return r.callFilter, r.callFilterErr
}

// InferImplements detects interface implementations from method sets.
func (r *Resolver) InferImplements(ctx context.Context) (int, error) {
	if ctx == nil {
		return 0, graph_store.ErrNilContext
	}
	return passes.InferImplements(ctx, r.graph)
}

// ResolveDynamicDispatch annotates dynamic call edges with candidate evidence.
func (r *Resolver) ResolveDynamicDispatch(ctx context.Context) (int, error) {
	if ctx == nil {
		return 0, graph_store.ErrNilContext
	}
	return passes.ResolveSpeculativeDispatch(ctx, r.graph)
}

// NormalizeExternalCallProvenance upgrades structured external call metadata.
func (r *Resolver) NormalizeExternalCallProvenance(ctx context.Context) (int, error) {
	if ctx == nil {
		return 0, graph_store.ErrNilContext
	}
	return passes.NormalizeExternalCallProvenance(ctx, r.graph)
}

// BindBareNames resolves bare identifier references to their definitions.
func (r *Resolver) BindBareNames(ctx context.Context) (int, error) {
	if ctx == nil {
		return 0, graph_store.ErrNilContext
	}
	return passes.BindBareNameScopeRefs(ctx, r.graph)
}

// RebindReceivers re-resolves method calls after receiver types are inferred.
func (r *Resolver) RebindReceivers(ctx context.Context) (int, error) {
	if ctx == nil {
		return 0, graph_store.ErrNilContext
	}
	return passes.ResolveMethodCallRebind(ctx, r.graph)
}

// syntheticOrigin classifies unresolved synthetic edges by evidence shape rather than provider identity.
func syntheticOrigin(kind basetypes.EdgeKind) string {
	if kind == basetypes.EdgeReads {
		return basetypes.OriginSpeculative
	}
	return basetypes.OriginASTInferredFallback
}

// syntheticResolverReason explains whether an unresolved synthetic edge is dynamic or structurally incomplete.
func syntheticResolverReason(kind basetypes.EdgeKind) string {
	if kind == basetypes.EdgeReads {
		return basetypes.ResolverReasonCrossFileOrDynamic
	}
	return basetypes.ResolverReasonUnresolvedTarget
}
func isBuiltinNode(node *basetypes.Node) bool {
	return node != nil && node.SystemLayer == basetypes.SystemLayerBuiltin
}
func isSyntheticNode(node *basetypes.Node) bool {
	if node == nil || node.Meta == nil {
		return false
	}
	synthetic, _ := node.Meta[basetypes.MetaSynthetic].(bool)
	return synthetic
}
func apiArityCompatible(expected, actual *basetypes.ArityRange) bool {
	if expected == nil || actual == nil {
		return true
	}
	return expected.Intersects(*actual)
}
func toNodeSymbolName(toNode basetypes.ToNode) string {
	if toNode.Name != "" {
		return toNode.Name
	}
	return toNode.Method
}
func methodSetVisitKey(typeID string, pointer bool) string {
	if pointer {
		return typeID + "\x00pointer"
	}
	return typeID + "\x00value"
}
func builtinReceiverPkgName(receiverType string, language string) string {
	if language == basetypes.LanguageJava || language == basetypes.LanguageKotlin {
		switch receiverType {
		case "Runtime", "ProcessBuilder", "Process", "Class":
			return "java.lang"
		}
	}
	return ""
}
func (r *Resolver) callerNode(ctx *ResolverContext, e *basetypes.Edge) *basetypes.Node {
	if n := ctx.nodeByID[e.From]; n != nil {
		return n
	}
	return nil
}
func callerFilePath(n *basetypes.Node, e *basetypes.Edge) string {
	if n != nil && n.FilePath != "" {
		return n.FilePath
	}
	return e.SourceFile
}
func callerPkgName(n *basetypes.Node) string {
	if n == nil {
		return ""
	}
	return pkgName(n)
}
func edgeCallArgCount(edge *basetypes.Edge, target basetypes.ToNode) *basetypes.ArityRange {
	if edge != nil && edge.ArgCount != nil {
		return edge.ArgCount
	}
	return target.ArgCount
}
func externalTargetName(target basetypes.ToNode) string {
	if target.Method != "" {
		return target.Method
	}
	return target.Name
}
func edgeNodeName(node *basetypes.Node) string {
	if node == nil {
		return ""
	}
	return node.Name
}
func repoModulePath(repoPrefix string) string {
	if index := strings.IndexByte(repoPrefix, '|'); index >= 0 {
		repoPrefix = repoPrefix[:index]
	}
	return strings.TrimSuffix(strings.TrimSpace(repoPrefix), "/")
}

// repositoryCandidate returns candidates in the same repository.
func repositoryCandidate(candidates []*basetypes.Node, callerRepo string) *basetypes.Node {
	return firstCandidate(candidates, func(node *basetypes.Node) bool {
		return callerRepo != "" && (node.RepoPrefix == callerRepo || node.PkgName == callerRepo)
	})
}
func rCallerNode(ctx *ResolverContext, edge *basetypes.Edge) *basetypes.Node {
	if ctx == nil || edge == nil {
		return nil
	}
	return ctx.nodeByID[edge.From]
}
func (r *Resolver) SetGraph(g graph_store.ContextGraphWriter) {
	if g == nil {
		return
	}
	r.graph = g
}
func targetKind(node *basetypes.Node) basetypes.NodeKind {
	if node == nil {
		return ""
	}
	return node.Kind
}
func typeRelationKindMatches(nodeKind basetypes.NodeKind, edgeKind basetypes.EdgeKind) bool {
	if nodeKind == basetypes.KindType {
		return true
	}
	return edgeKind == basetypes.EdgeImplements && nodeKind == basetypes.KindInterface
}

// DynamicDispatchResolver resolves parser-emitted dynamic call facts into
// bounded candidate evidence without materializing speculative call edges.
type DynamicDispatchResolver interface {
	ResolveDynamicDispatch(context.Context) (int, error)
}

func dirMatchesImport(dir, importPath string) bool {
	dir = canonicalGraphPath(dir)
	importPath = canonicalGraphPath(importPath)
	return dir == importPath || strings.HasSuffix(dir, "/"+importPath)
}

// RunResult contains one resolver invocation outcome without shared mutable metrics.
type RunResult struct {
	Resolved int               `json:"resolved"`
	Metrics  ResolutionMetrics `json:"metrics"`
}

// ResolveSpeculativeDispatch preserves the existing resolver entry point while
// delegating to the candidate-evidence implementation.
func (r *Resolver) ResolveSpeculativeDispatch(ctx context.Context) (int, error) {
	return r.ResolveDynamicDispatch(ctx)
}

// annotateCandidateMeta records candidate set metadata for low-confidence candidate resolution.
func annotateCandidateMeta(e *basetypes.Edge, candidates []*basetypes.Node, source string) {
	annotateCandidateEvidence(e, candidates, "name_or_path", source, "", "")
}

// canonicalGraphPath normalizes logical graph paths independently of the host OS.
func canonicalGraphPath(value string) string {
	return strings.TrimSpace(strings.ReplaceAll(value, "\\", "/"))
}

// canonicalGraphDir returns the slash-normalized directory of a logical graph path.
func canonicalGraphDir(value string) string {
	return path.Dir(canonicalGraphPath(value))
}

type methodSetRelation struct {
	targetID string
	pointer  bool
}
type builtinMethodSpec struct {
	pkgName string
	name    string
	layer   basetypes.SystemLayer
}

func (s builtinMethodSpec) packageName() string {
	if s.layer == basetypes.SystemLayerStdlib {
		return s.pkgName
	}
	return ""
}

const (
	receiverConstraintInactive receiverConstraintMode = iota
	receiverConstraintHard
)

// receiverRelationLanguageAllows requires language evidence before using relations.
func receiverRelationLanguageAllows(ctx *ResolverContext, edge *basetypes.Edge, candidate *basetypes.Node) bool {
	return receiverLanguage(ctx, edge, candidate) != ""
}

type importBindingFileKey struct {
	scopeID  string
	filePath string
}
type depModuleEntry struct {
	modulePath string
	node       *basetypes.Node
}

// isCallableNode checks whether the node can serve as a call relationship target.
func isCallableNode(candidate *basetypes.Node) bool {
	return candidate != nil && !basetypes.IsCandidateNode(candidate) && (candidate.Kind == basetypes.KindFunction || candidate.Kind == basetypes.KindMethod)
}

type factoryReceiverCandidate struct {
	factory resolverFactorySpec
	method  resolverMethodSpec
}

// isUnresolvedEndpoint checks whether an arbitrary endpoint ID is in unresolved form.
func isUnresolvedEndpoint(id string) bool {
	return repoutils.IsUnresolvedTarget(id)
}

// SetWorkspaceMembership installs the workspace lookup callback for cross-repo resolution.
func (r *Resolver) SetWorkspaceMembership(fn WorkspaceMembership) {
	r.workspaceMembership = fn
}
func (r *Resolver) resolveSyntheticTypeRelation(ctx *ResolverContext, e *basetypes.Edge, tn basetypes.ToNode, targetName string) bool {
	tn.NodeKind = syntheticTypeRelationNodeKind(e.Kind, tn.NodeKind)
	return r.resolveSyntheticUnresolved(ctx, e, tn, targetName)
}
func isMethodSetTypeNode(node *basetypes.Node) bool {
	return node != nil && (node.Kind == basetypes.KindType || node.Kind == basetypes.KindInterface)
}
func typeRefIsPointer(typeName string) bool {
	return strings.HasPrefix(strings.TrimSpace(typeName), "*")
}
func isCallableTarget(target basetypes.ToNode) bool {
	return target.NodeKind == basetypes.KindFunction || target.NodeKind == basetypes.KindMethod
}
func receiverNameMatches(local *basetypes.Node, receiver string) bool {
	return local != nil && (receiver == "" || edgeNodeName(local) == receiver)
}
func receiverConstraintIsStrong(e *basetypes.Edge) bool {
	return receiverConstraintModeOf(e) == receiverConstraintHard
}

type reexportCandidate struct {
	node *basetypes.Node
}

// WorkspaceMembership maps a repo prefix to its workspace ID.
// Used by cross-repo resolution to determine workspace boundaries.
type WorkspaceMembership func(repoPrefix string) string

func New(g graph_store.ContextGraphWriter) *Resolver {
	return &Resolver{graph: g}
}
func filepathKey(path string) string {
	return canonicalGraphPath(path)
}
func isTypeRelationEdge(kind basetypes.EdgeKind) bool {
	return kind == basetypes.EdgeExtends || kind == basetypes.EdgeImplements
}
func (r *Resolver) Graph() graph_store.ContextGraphWriter { return r.graph }
