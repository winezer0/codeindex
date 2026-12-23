package flowhttp

import (
	"strings"

	"github.com/winezer0/codeindex/graph/graphquery/chaindedup"
	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/graphview"
)

// mergeEquivalentFlowEntries collapses route Event projections into Contract paths.
func mergeEquivalentFlowEntries(paths []flowPath) []flowPath {
	if len(paths) < 2 {
		return paths
	}
	candidates := make([]chaindedup.EntryCandidate, len(paths))
	for index, path := range paths {
		candidate := chaindedup.EntryCandidate{Nodes: flowPathNodeIDs(path), Edges: flowPathEdgeKinds(path), Confidence: path.Confidence, StableKey: flowPathStableKey(path)}
		if len(path.Nodes) > 0 && path.Nodes[0] != nil {
			root := path.Nodes[0]
			candidate.RootID = root.ID
			candidate.RootKind = basetypes.NodeKind(root.Kind)
			candidate.FilePath = root.FilePath
			candidate.Line = root.StartLine
			candidate.BindingKey = flowEntryBindingKey(path)
			candidate.Canonical = flowContractEntryCanonical(root, path)
		}
		candidates[index] = candidate
	}
	selections := chaindedup.RetainEntries(candidates)
	result := make([]flowPath, 0, len(selections))
	for _, selection := range selections {
		path := paths[selection.Primary]
		for _, alternative := range selection.Alternatives {
			if evidence, ok := flowPathEntryEvidence(paths[alternative]); ok {
				path.EntryEvidence = append(path.EntryEvidence, evidence)
			}
		}
		result = append(result, path)
	}
	return result
}

const contractBindingResolved = "resolved"

// flowContractEntryCanonical reports whether a contract may dominate fallback evidence.
func flowContractEntryCanonical(root *graphview.Node, path flowPath) bool {
	if root == nil || root.Kind != string(basetypes.KindContract) ||
		(root.ContractBindingStatus != "" && root.ContractBindingStatus != contractBindingResolved) {
		return false
	}
	if binding, ok := flowEntryFrameworkBinding(path); ok {
		return binding.HasRouteIdentity()
	}
	return false
}

// flowEntryBindingKey returns the stable route operation and handler identity.
func flowEntryBindingKey(path flowPath) string {
	if len(path.Nodes) < 2 || path.Nodes[0] == nil || path.Nodes[1] == nil || len(path.Edges) == 0 ||
		path.Edges[0] == nil || path.Edges[0].Kind != string(basetypes.EdgeRouteToHandler) {
		return ""
	}
	if binding, ok := flowEntryFrameworkBinding(path); ok {
		return strings.Join([]string{string(binding.Kind), binding.RegistrationID, binding.DispatchID, binding.TargetCallableID}, "\x00")
	}
	return ""
}

// flowEntryFrameworkBinding reads the authoritative route identity from the projected entry edge.
func flowEntryFrameworkBinding(path flowPath) (basetypes.FrameworkBinding, bool) {
	if len(path.Edges) == 0 || path.Edges[0] == nil {
		return basetypes.FrameworkBinding{}, false
	}
	binding, ok := graphview.FrameworkBindingOf(path.Edges[0])
	return binding, ok && binding.HasRouteIdentity()
}

// flowPathEntryEvidence projects a merged root as auxiliary evidence.
func flowPathEntryEvidence(path flowPath) (flowEntryEvidence, bool) {
	if len(path.Nodes) == 0 || path.Nodes[0] == nil {
		return flowEntryEvidence{}, false
	}
	root := path.Nodes[0]
	return flowEntryEvidence{NodeID: root.ID, Kind: root.Kind, Name: root.QualName, FilePath: root.FilePath, Line: root.StartLine, Confidence: path.Confidence}, true
}
