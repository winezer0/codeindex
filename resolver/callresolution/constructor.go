package callresolution

import "github.com/winezer0/parser/basetypes"

// ConstructorRequest contains normalized unresolved-call facts.
type ConstructorRequest struct {
	EdgeKind    basetypes.EdgeKind
	Unresolved  bool
	Target      basetypes.ToNode
	Constructor bool
}

// ConstructorTarget returns the type name of a constructor-shaped unresolved call.
func ConstructorTarget(request ConstructorRequest) string {
	if request.EdgeKind != basetypes.EdgeCalls || !request.Unresolved {
		return ""
	}
	target := request.Target
	if target.Name == "" {
		target.Name = target.Method
	}
	if target.Name == "" || target.NodeKind != basetypes.KindType && !request.Constructor {
		return ""
	}
	return target.Name
}
