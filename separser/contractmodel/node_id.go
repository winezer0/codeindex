package contractmodel

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/winezer0/parser/basetypes"
)

const routeInstanceTypeFormat = "%s:%q:%q"

// ContractInstanceType keeps independently scoped route registrations distinct in storage.
func ContractInstanceType(c Contract) string {
	if c.Role != RoleProvider || (c.Type != ContractHTTP && c.Type != ContractWS) {
		return string(c.Role)
	}
	scope, _ := c.Meta[basetypes.MetaRouterScopeID].(string)
	framework, _ := c.Meta[basetypes.MetaFramework].(string)
	if scope == "" && framework == "" {
		return string(c.Role)
	}
	return fmt.Sprintf(routeInstanceTypeFormat, c.Role, scope, framework)
}

// ContractQualName returns the readable contract name used by graph nodes.
// It is deliberately independent from SymbolID and the graph instance ID.
func ContractQualName(c Contract) string {
	if name := strings.TrimSpace(c.QualName); name != "" {
		return name
	}
	return c.ID
}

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
		QualName:   ContractQualName(c),
		TypeName:   ContractInstanceType(c),
		FilePath:   filepath.ToSlash(c.FilePath),
		StartLine:  c.Line,
		StartCol:   c.Column,
		PkgName:    c.PkgName,
		Language:   c.Language,
		IsResolved: true,
	}).ToNodeID()
}
