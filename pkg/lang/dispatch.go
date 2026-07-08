package lang

// DispatchInfo 描述一个方法调用在给定语言中的调度特征。
// resolver 可根据此信息选择解析策略和置信度。
type DispatchInfo struct {
	// ResolveStrategy 推荐的解析策略。
	ResolveStrategy ResolveStrategy
	// IsInterfaceDispatch 是否为接口/trait 调度。
	IsInterfaceDispatch bool
	// MayUseInheritance 是否可以通过继承链解析。
	MayUseInheritance bool
	// MayUseReceiverType 是否可以通过接收者类型解析。
	MayUseReceiverType bool
	// BuiltinCategory 如果该方法是内置方法，返回其分类（如 "array", "string"）。
	BuiltinCategory string
}

// ResolveStrategy 描述 resolver 对特定方法调用的推荐解析策略。
type ResolveStrategy int

const (
	// ResolveNormal 标准解析（名字 + 位置 + 可达性）。
	ResolveNormal ResolveStrategy = iota
	// ResolveInheritance 优先走继承链解析。
	ResolveInheritance
	// ResolveReceiverType 依赖接收者类型提示解析。
	ResolveReceiverType
	// ResolveDispatch 标记为接口调度（多候选）。
	ResolveDispatch
	// ResolveBuiltin 标记为内置方法。
	ResolveBuiltin
	// ResolveExternal 标记为外部包调用。
	ResolveExternal
)

// ClassifyCall 根据语言和方法名推断调用特征。
// 用于 resolver 在选择解析策略前做快速分类。
//
//   - lang: 调用者语言。
//   - methodName: 方法名（不含接收者）。
//   - hasReceiverType: 是否已知接收者类型。
//   - hasReceiverEdge: 是否有关联的 receiver_type Meta。
func ClassifyCall(lang string, methodName string, hasReceiverType bool) DispatchInfo {
	t := Of(lang)

	info := DispatchInfo{
		MayUseInheritance:   t.ObjectSystem == ObjClass,
		MayUseReceiverType:  hasReceiverType,
		IsInterfaceDispatch: hasReceiverType && t.Dispatch == DispatchInterface,
	}

	switch t.Dispatch {
	case DispatchStatic:
		info.ResolveStrategy = ResolveNormal
		info.MayUseInheritance = false
	case DispatchVirtual:
		if hasReceiverType {
			info.ResolveStrategy = ResolveReceiverType
			info.MayUseInheritance = t.ObjectSystem == ObjClass || t.ObjectSystem == ObjTrait
		} else {
			info.ResolveStrategy = ResolveNormal
		}
	case DispatchInterface:
		if hasReceiverType {
			info.ResolveStrategy = ResolveReceiverType
			info.IsInterfaceDispatch = true
		} else {
			info.ResolveStrategy = ResolveNormal
		}
	}

	if bc, ok := knownBuiltin(lang, methodName); ok {
		info.ResolveStrategy = ResolveBuiltin
		info.BuiltinCategory = bc
	}

	return info
}

var builtinRegistry = map[ID]map[string]string{
	JavaScript: jsBuiltins,
	TypeScript: jsBuiltins, // TS shares JS builtins
	Python:     pyBuiltins,
}

func knownBuiltin(lang string, method string) (string, bool) {
	id := Normalize(lang)
	methods, ok := builtinRegistry[id]
	if !ok {
		return "", false
	}
	cat, ok := methods[method]
	return cat, ok
}

var jsBuiltins = map[string]string{
	"push": "array", "pop": "array", "shift": "array", "unshift": "array",
	"map": "array", "filter": "array", "reduce": "array", "forEach": "array",
	"concat": "array/string", "slice": "array/string",
	"includes": "array/string", "indexOf": "array/string",
	"charAt": "string", "split": "string", "substring": "string",
	"toLowerCase": "string", "toUpperCase": "string", "trim": "string",
	"then": "promise", "catch": "promise", "finally": "promise",
	"querySelector": "dom", "querySelectorAll": "dom",
}

var pyBuiltins = map[string]string{
	"append": "list", "extend": "list", "pop": "list", "remove": "list",
	"sort": "list", "reverse": "list",
	"split": "str", "strip": "str", "join": "str", "replace": "str",
	"upper": "str", "lower": "str", "startswith": "str", "endswith": "str",
	"keys": "dict", "values": "dict", "items": "dict", "get": "dict",
	"add": "set", "discard": "set", "union": "set",
}
