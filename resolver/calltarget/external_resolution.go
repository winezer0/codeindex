// External catalog resolution, public pass facade, and resolver construction.
package calltarget

import (
	"context"
	"path"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/codeindex/resolver/callfilter"
	"github.com/winezer0/codeindex/resolver/candidaterank"
	"github.com/winezer0/codeindex/resolver/catalogcandidate"
	"github.com/winezer0/codeindex/resolver/passes"
	"github.com/winezer0/codeindex/resolver/resolution"
	"github.com/winezer0/codeindex/resolver/resolutionmetrics"
	"github.com/winezer0/codeindex/resolver/syntheticresolve"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/stdlib"
)

const maxCatalogFunctionCandidates = resolution.DefaultCandidateLimit

// builtinTargetNodeKind selects the materialized kind for a builtin target.
func builtinTargetNodeKind(_ basetypes.EdgeKind, builtinKind basetypes.NodeKind, target basetypes.ToNode) basetypes.NodeKind {
	if target.Method != "" || builtinKind == basetypes.KindMethod {
		return basetypes.KindMethod
	}
	switch builtinKind {
	case basetypes.KindType:
		return basetypes.KindType
	case basetypes.KindConstant:
		return basetypes.KindConstant
	default:
		return basetypes.KindFunction
	}
}

// resolveUnresolvedFunctionCandidates records bounded catalog candidates for an unqualified function call.
func (r *Resolver) resolveUnresolvedFunctionCandidates(ctx *ResolverContext, edge *basetypes.Edge, functionName string) (bool, error) {
	if r == nil || ctx == nil || edge == nil || edge.Kind != basetypes.EdgeCalls || functionName == "" {
		return false, nil
	}
	plan := catalogcandidate.PlanCandidates(catalogcandidate.RankFunctions(edge.ArgCount, stdlib.FindFunctionCandidatesByName(edgeLanguage(edge), functionName)), maxCatalogFunctionCandidates)
	inputs, err := catalogcandidate.Materialize(plan, func(spec catalogcandidate.RankedFunction) (resolution.Candidate, error) {
		node, materializeErr := r.materializeExternalFunctionCandidate(ctx, edge, spec.Function)
		return resolution.Candidate{Node: node, Rank: spec.Rank, Supports: []basetypes.CandidateSupport{
			resolution.Support(basetypes.CandidateMatchFunctionNameArity, basetypes.ResolverReasonAPIFunctionNameArity, basetypes.OriginTextMatched, basetypes.EvidenceHeuristic, "", ""),
		}}, materializeErr
	})
	if err != nil {
		return false, err
	}
	if plan.Truncated {
		return applyCatalogCandidateLimit(edge, plan.Total, plan.Limit, basetypes.ResolverReasonAPIFunctionNameArity), nil
	}
	if len(inputs) == 0 {
		return false, nil
	}
	return annotateRankedCandidateEvidence(ctx, edge, inputs, basetypes.ResolverReasonAPIFunctionNameArity), nil
}

// applyCatalogCandidateLimit records an over-limit catalog result without materializing nodes.
func applyCatalogCandidateLimit(edge *basetypes.Edge, total, limit int, source string) bool {
	origin := edge.Origin
	if origin == "" {
		origin = basetypes.OriginTextMatched
	}
	decision := resolution.Decision{State: basetypes.ResolutionUnresolved, Evidence: basetypes.EvidenceHeuristic, Origin: origin,
		Reason: basetypes.ResolverReasonCandidateLimitExceeded, Source: source, CandidateTotal: total, CandidateLimit: limit, Truncated: true}
	return decision.Apply(edge).Changed
}

// structuralCandidateRank orders candidates by call-site evidence without changing confidence.
func structuralCandidateRank(edge *basetypes.Edge, candidate *basetypes.Node, importPath string) int {
	if edge == nil {
		return 0
	}
	expectedPath := strings.TrimSpace(importPath)
	if expectedPath == "" {
		expectedPath = exactImportPath(edge)
	}
	return candidaterank.Structural(candidaterank.CallFacts{Language: edgeLanguage(edge), ImportPath: expectedPath, ReceiverType: edgeReceiverType(edge), ArgCount: edge.ArgCount}, candidate)
}

// materializeExternalFunctionCandidate persists a candidate node without confirming the call edge.
func (r *Resolver) materializeExternalFunctionCandidate(ctx *ResolverContext, edge *basetypes.Edge, function stdlib.Function) (*basetypes.Node, error) {
	if r == nil || r.graph == nil || ctx == nil || edge == nil || function.PackagePath == "" || function.Name == "" {
		return nil, nil
	}
	fallback := ctx.nodeByID[edge.From]
	if fallback == nil {
		var err error
		fallback, err = graph_store.ReadNodeStrict(ctx.context, r.graph, edge.From)
		if err != nil {
			return nil, err
		}
	}
	persisted, err := syntheticresolve.FunctionCandidate(ctx.context, r.graph, fallback, function)
	if err != nil || persisted == nil {
		return nil, err
	}
	if err := ensureResolverNode(ctx, r.graph, persisted); err != nil {
		return nil, err
	}
	return persisted, nil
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
	Resolved int                       `json:"resolved"`
	Metrics  resolutionmetrics.Metrics `json:"metrics"`
}

// ResolveSpeculativeDispatch preserves the existing resolver entry point while
// delegating to the candidate-evidence implementation.
func (r *Resolver) ResolveSpeculativeDispatch(ctx context.Context) (int, error) {
	return r.ResolveDynamicDispatch(ctx)
}

// annotateCandidateMeta records candidate set metadata for low-confidence candidate resolution.
func annotateCandidateMeta(ctx *ResolverContext, e *basetypes.Edge, candidates []*basetypes.Node, source string) {
	annotateCandidateEvidence(ctx, e, candidates, basetypes.CandidateMatchNameOrPath, source, "", "")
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
	argCount *basetypes.ArityRange
	pkgName  string
	name     string
	layer    basetypes.SystemLayer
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

type importBindingFileKey struct {
	scopeID  string
	filePath string
}
type depModuleEntry struct {
	modulePath string
	node       *basetypes.Node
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

type reexportCandidate struct {
	node *basetypes.Node
}

// WorkspaceMembership maps a repo prefix to its workspace ID.
// Used by cross-repo resolution to determine workspace boundaries.
type WorkspaceMembership func(repoPrefix string) string

func New(g graph_store.ContextGraphWriter) *Resolver {
	return &Resolver{graph: g, stdlibCallableFallbackEnabled: true}
}
func filepathKey(path string) string {
	return canonicalGraphPath(path)
}
func isTypeRelationEdge(kind basetypes.EdgeKind) bool {
	return kind == basetypes.EdgeExtends || kind == basetypes.EdgeImplements
}
func (r *Resolver) Graph() graph_store.ContextGraphWriter { return r.graph }
