package contractmodel

import (
	"path/filepath"

	"github.com/winezer0/parser/basetypes"
)

// ContractNodeID returns the actual graph node ID corresponding to the Contract.
func ContractNodeID(c Contract) string {
	if c.NodeID != "" {
		return c.NodeID
	}
	return (basetypes.ToNode{
		NodeKind:   basetypes.KindContract,
		Name:       c.ID,
		QualName:   c.SymbolID,
		TypeName:   string(c.Role),
		FilePath:   filepath.ToSlash(c.FilePath),
		StartLine:  c.Line,
		PkgName:    c.PkgName,
		Language:   c.Language,
		IsResolved: true,
	}).ToNodeID()
}
