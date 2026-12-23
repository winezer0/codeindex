package toolscontract

import (
	"fmt"

	"github.com/winezer0/codeindex/graph/graphquery/chaindedup"
	"github.com/winezer0/parser/basetypes"
)

// SelectedFlowPath is a display selection referencing unchanged original query evidence.
type SelectedFlowPath struct {
	SinkLineMin     int      `json:"sink_line_min,omitempty"`
	SinkLineMax     int      `json:"sink_line_max,omitempty"`
	PathID          string   `json:"path_id"`
	DuplicateChains []string `json:"duplicate_chains,omitempty"`
}

// EntryFromPath projects authoritative registration and ordered execution occurrences.
// Missing bindings, root kinds or coordinates remain unknown, never inferred from names.
func EntryFromPath(path GraphPath, root NodeInfo, group, stable string) chaindedup.EntryCandidate {
	result := chaindedup.EntryCandidate{Nodes: path.NodeIDs, RootKind: root.Kind, GroupKey: group, StableKey: stable, Confidence: path.Confidence, Incomplete: path.Truncated}
	if len(path.NodeIDs) == 0 {
		return result
	}
	result.RootID = path.NodeIDs[0]
	for _, edge := range path.Edges {
		result.Edges = append(result.Edges, string(edge.Kind))
		identity, err := edge.EvidenceIdentity()
		if err != nil || !edge.HasChainPosition() {
			identity = ""
		}
		result.Occurrences = append(result.Occurrences, identity)
	}
	if len(path.Edges) == 0 || len(path.NodeIDs) < 2 {
		return result
	}
	first := path.Edges[0]
	binding, ok := basetypes.FrameworkBindingFromMeta(first.Meta)
	if !ok || !binding.HasRouteIdentity() || first.Kind != basetypes.EdgeRouteToHandler || binding.TargetCallableID != path.NodeIDs[1] {
		return result
	}
	suffix, err := EvidencePathID(GraphPath{NodeIDs: path.NodeIDs[1:], Edges: path.Edges[1:]})
	if err != nil {
		return result
	}
	result.FilePath, result.Line = first.SourceFile, first.Line
	result.Canonical = root.Kind == basetypes.KindContract
	result.BindingKey = fmt.Sprintf("%q:%q:%q", binding.RegistrationID, binding.DispatchID, suffix)
	return result
}
