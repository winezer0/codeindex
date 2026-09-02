package contractmodel

import (
	"path/filepath"

	"github.com/winezer0/parser/basetypes"
)

// ContractNodeID returns the graph instance ID for a Contract.
// The contract's canonical identity remains in Contract.ID and in the node's
// Name/QualName; location and role distinguish concrete provider/consumer instances.
func ContractNodeID(c Contract) string {
	if c.NodeID != "" {
		return c.NodeID
	}
	return (basetypes.ToNode{
		NodeKind:   basetypes.KindContract,
		Name:       c.ID,
		QualName:   c.ID,
		TypeName:   string(c.Role),
		FilePath:   filepath.ToSlash(c.FilePath),
		StartLine:  c.Line,
		PkgName:    c.PkgName,
		Language:   c.Language,
		IsResolved: true,
	}).ToNodeID()
}
