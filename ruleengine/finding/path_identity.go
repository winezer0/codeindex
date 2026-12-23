package finding

import (
	"fmt"
	"strings"

	"github.com/winezer0/codeindex/graph/graphquery/chaindedup"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// SemanticPathNodeIdentities returns the canonical ordered node identities in a path.
// Adjacent repeated nodes are collapsed and edge metadata is excluded.
func SemanticPathNodeIdentities(hops []PathHop) []string {
	if len(hops) == 0 {
		return nil
	}
	identities := make([]string, 0, len(hops)+1)
	previous := ""
	for _, hop := range hops {
		for _, node := range []*toolscontract.NodeInfo{hop.From, hop.To} {
			identity := NodeIdentity(node)
			if identity == "" || identity == previous {
				continue
			}
			identities = append(identities, identity)
			previous = identity
		}
	}
	return identities
}

// SemanticPathIdentity returns the deterministic identity of an ordered node path.
// Edge metadata is intentionally excluded so equivalent node paths share one identity.
func SemanticPathIdentity(hops []PathHop) string {
	identities := SemanticPathNodeIdentities(hops)
	if len(identities) == 0 {
		return ""
	}
	var builder strings.Builder
	for _, identity := range identities {
		writePathIdentityPart(&builder, identity)
	}
	return builder.String()
}

// SemanticPathID returns the shared codeindex hash for an ordered semantic node path.
func SemanticPathID(hops []PathHop) string {
	return chaindedup.PathID(SemanticPathNodeIdentities(hops))
}

// SemanticPathEdgeKinds returns the ordered edge kinds in a path.
func SemanticPathEdgeKinds(hops []PathHop) []string {
	if len(hops) == 0 {
		return nil
	}
	kinds := make([]string, 0, len(hops))
	for _, hop := range hops {
		if hop.Edge == nil {
			kinds = append(kinds, "")
			continue
		}
		kinds = append(kinds, string(hop.Edge.Kind))
	}
	return kinds
}

// SemanticStrictPathID returns the shared ID for ordered nodes and edge kinds.
func SemanticStrictPathID(hops []PathHop) string {
	return chaindedup.StrictPathID(SemanticPathNodeIdentities(hops), SemanticPathEdgeKinds(hops))
}

// NodeIdentity returns the canonical source location and symbol identity of a graph node.
func NodeIdentity(node *toolscontract.NodeInfo) string {
	if node == nil {
		return ""
	}
	filePath := strings.ToLower(basetypes.NormalizePhysicalPath(strings.TrimSpace(node.FilePath)))
	symbol := strings.TrimSpace(node.QualName)
	if symbol == "" {
		symbol = strings.TrimSpace(node.Name)
	}
	if symbol == "" {
		symbol = strings.TrimSpace(node.ID)
	}
	if filePath == "" && node.StartLine == 0 && node.StartCol == 0 && symbol == "" {
		return ""
	}
	return strings.Join([]string{
		filePath,
		fmt.Sprintf("%d", node.StartLine),
		fmt.Sprintf("%d", node.StartCol),
		symbol,
	}, "\x00")
}

func writePathIdentityPart(builder *strings.Builder, value string) {
	fmt.Fprintf(builder, "%d:%s", len(value), value)
}
