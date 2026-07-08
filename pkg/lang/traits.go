package lang

// Traits 描述一种编程语言在函数调用、参数传递、OOP 等方面的静态语义特征。
// 这些特征是编译期确定的，不依赖动态分析或 LSP。
type Traits struct {
	// ParamPassing 描述该语言参数传递的语义规则。
	ParamPassing ParamStyle
	// Overloading 描述该语言是否支持函数/方法重载。
	Overloading OverloadStyle
	// ObjectSystem 描述该语言的面向对象体系。
	ObjectSystem ObjectModel
	// Dispatch 描述方法调度的方式。
	Dispatch DispatchKind
	// CallsiteParamKnown 表示索引器是否能在调用处记录实参个数。
	// 即使语言支持变参，仍可通过实参个数做初步排歧。
	CallsiteParamKnown bool
	// HasDefaultParams 表示该语言是否支持默认参数值。
	HasDefaultParams bool
	// HasNamedParams 表示该语言是否支持命名实参（如 Python 的 kwarg）。
	HasNamedParams bool
}

// ParamStyle 描述该语言的参数传递约定。
type ParamStyle int

const (
	// ParamFixed 表示所有函数参数个数固定，无变参、无默认值。
	ParamFixed ParamStyle = iota
	// ParamVariadicSuffix 表示最后一个参数是变参（Go `...T`, Java `T...`, C `...`）。
	ParamVariadicSuffix
	// ParamVariadicAny 表示通过语言内置容器接受任意参数（Python `*args`, Ruby `*`）。
	ParamVariadicAny
	// ParamKeyword 支持位置参数和关键字参数（Python `*args, **kwargs`）。
	ParamKeyword
	// ParamDefault 支持默认参数值（Kotlin, Scala, TS `?`, C++ default）。
	ParamDefault
	// ParamMixed 同时支持默认参数和变参（C++ 默认 + `...`, Kotlin 默认 + `vararg`）。
	ParamMixed
)

// OverloadStyle 描述该语言的重载支持程度。
type OverloadStyle int

const (
	// OverloadNone 不支持重载（Go, C, Rust, Python, Ruby, JS/TS）。
	OverloadNone OverloadStyle = iota
	// OverloadByName 仅方法名重载（C# partial, Java 泛型擦除后）。
	// 参数计数/类型仍可用于排歧。
	OverloadByName
	// OverloadFull 完整的参数类型重载（Java, C++, C#, Scala, Kotlin）。
	OverloadFull
)

// ObjectModel 描述该语言的 OOP 体系。
type ObjectModel int

const (
	// ObjNone 无 OOP 支持（C, Rust）。
	ObjNone ObjectModel = iota
	// ObjClass 基于类的 OOP（Java, C#, C++, Kotlin, PHP, Python, Dart, TS）。
	ObjClass
	// ObjStruct 基于结构体的"继承"模拟（Go 结构体嵌套, C 嵌套结构体）。
	ObjStruct
	// ObjTrait 基于 trait 的类型系统（Rust, Scala）。
	ObjTrait
	// ObjDuck 基于鸭子类型（JavaScript, Ruby, Python 运行时）。
	ObjDuck
	// ObjSingleton 基于单例对象（Scala object, Kotlin object）。
	ObjSingleton
)

// DispatchKind 描述该语言的方法调度方式。
type DispatchKind int

const (
	// DispatchStatic 编译期静态调度（C, Go 接口外, Rust trait 外）。
	DispatchStatic DispatchKind = iota
	// DispatchVirtual 运行期虚方法表调度（Java 默认, C++ virtual, C#, Kotlin 默认）。
	DispatchVirtual
	// DispatchInterface 通过接口/trait 的动态调度（Go 接口, Rust trait object, Java 接口）。
	DispatchInterface
)

// langTraits 是内建语言的 Traits 表。
// Key 是 Normalize 后的 ID，可使用 String() 引用。
var langTraits = map[ID]Traits{
	C: {
		ParamPassing:       ParamFixed,
		Overloading:        OverloadNone,
		ObjectSystem:       ObjNone,
		Dispatch:           DispatchStatic,
		CallsiteParamKnown: false,
	},
	Cpp: {
		ParamPassing:       ParamMixed,
		Overloading:        OverloadFull,
		ObjectSystem:       ObjClass,
		Dispatch:           DispatchVirtual,
		CallsiteParamKnown: false,
		HasDefaultParams:   true,
	},
	CSharp: {
		ParamPassing:       ParamMixed,
		Overloading:        OverloadFull,
		ObjectSystem:       ObjClass,
		Dispatch:           DispatchVirtual,
		CallsiteParamKnown: false,
		HasDefaultParams:   true,
	},
	Go: {
		ParamPassing:       ParamVariadicSuffix,
		Overloading:        OverloadNone,
		ObjectSystem:       ObjStruct,
		Dispatch:           DispatchInterface,
		CallsiteParamKnown: true,
		HasDefaultParams:   false,
	},
	Java: {
		ParamPassing:       ParamVariadicSuffix,
		Overloading:        OverloadFull,
		ObjectSystem:       ObjClass,
		Dispatch:           DispatchVirtual,
		CallsiteParamKnown: false,
		HasDefaultParams:   false,
	},
	JavaScript: {
		ParamPassing:       ParamVariadicAny,
		Overloading:        OverloadNone,
		ObjectSystem:       ObjDuck,
		Dispatch:           DispatchVirtual,
		CallsiteParamKnown: false,
		HasDefaultParams:   false,
		HasNamedParams:     false,
	},
	TypeScript: {
		ParamPassing:       ParamDefault,
		Overloading:        OverloadNone,
		ObjectSystem:       ObjClass,
		Dispatch:           DispatchVirtual,
		CallsiteParamKnown: false,
		HasDefaultParams:   true,
		HasNamedParams:     false,
	},
	Python: {
		ParamPassing:       ParamKeyword,
		Overloading:        OverloadNone,
		ObjectSystem:       ObjClass,
		Dispatch:           DispatchVirtual,
		CallsiteParamKnown: false,
		HasDefaultParams:   true,
		HasNamedParams:     true,
	},
	Ruby: {
		ParamPassing:       ParamVariadicAny,
		Overloading:        OverloadNone,
		ObjectSystem:       ObjClass,
		Dispatch:           DispatchVirtual,
		CallsiteParamKnown: false,
		HasDefaultParams:   false,
		HasNamedParams:     false,
	},
	Kotlin: {
		ParamPassing:       ParamMixed,
		Overloading:        OverloadFull,
		ObjectSystem:       ObjClass,
		Dispatch:           DispatchVirtual,
		CallsiteParamKnown: false,
		HasDefaultParams:   true,
	},
	Scala: {
		ParamPassing:       ParamMixed,
		Overloading:        OverloadFull,
		ObjectSystem:       ObjClass,
		Dispatch:           DispatchVirtual,
		CallsiteParamKnown: false,
		HasDefaultParams:   true,
	},
	PHP: {
		ParamPassing:       ParamDefault,
		Overloading:        OverloadNone,
		ObjectSystem:       ObjClass,
		Dispatch:           DispatchVirtual,
		CallsiteParamKnown: false,
		HasDefaultParams:   true,
	},
	Dart: {
		ParamPassing:       ParamDefault,
		Overloading:        OverloadNone,
		ObjectSystem:       ObjClass,
		Dispatch:           DispatchVirtual,
		CallsiteParamKnown: false,
		HasDefaultParams:   true,
		HasNamedParams:     true,
	},
	Rust: {
		ParamPassing:       ParamFixed,
		Overloading:        OverloadNone,
		ObjectSystem:       ObjTrait,
		Dispatch:           DispatchStatic,
		CallsiteParamKnown: false,
	},
	Groovy: {
		ParamPassing:       ParamDefault,
		Overloading:        OverloadFull,
		ObjectSystem:       ObjClass,
		Dispatch:           DispatchVirtual,
		CallsiteParamKnown: false,
		HasDefaultParams:   true,
	},
	Swift: {
		ParamPassing:       ParamMixed,
		Overloading:        OverloadFull,
		ObjectSystem:       ObjClass,
		Dispatch:           DispatchVirtual,
		CallsiteParamKnown: false,
		HasDefaultParams:   true,
		HasNamedParams:     true,
	},
	Zig: {
		ParamPassing:       ParamFixed,
		Overloading:        OverloadNone,
		ObjectSystem:       ObjNone,
		Dispatch:           DispatchStatic,
		CallsiteParamKnown: false,
	},
	ObjC: {
		ParamPassing:       ParamFixed,
		Overloading:        OverloadNone,
		ObjectSystem:       ObjClass,
		Dispatch:           DispatchVirtual,
		CallsiteParamKnown: false,
	},
}

// Of 返回指定语言的 Traits。语言字符串被 Normalize。
// 对未知语言返回零值（相当于最保守的默认值），方便渐进式添加。
func Of(raw string) Traits {
	id := Normalize(raw)
	t, ok := langTraits[id]
	if !ok {
		return Traits{
			ParamPassing: ParamFixed,
			Overloading:  OverloadNone,
			ObjectSystem: ObjNone,
			Dispatch:     DispatchStatic,
		}
	}
	return t
}

// SupportsOverloading 报告该语言是否支持函数/方法重载。
func SupportsOverloading(raw string) bool { return Of(raw).Overloading != OverloadNone }

// ParamMatchStrategy 返回适合该语言的参数匹配策略枚举。
func ParamMatchStrategy(raw string) ParamMatchMode { return Of(raw).ParamMatchMode() }

// ParamMatchMode 表示在参数数量不匹配时 resolver 应采取的行动。
type ParamMatchMode int

const (
	// ParamReject 拒绝参数数量不匹配的候选。
	ParamReject ParamMatchMode = iota
	// ParamAllowMin 仅要求声明参数 ≤ 实际参数（变参/默认参数场景）。
	ParamAllowMin
	// ParamAllowRange 允许一定范围内的偏差（可选参数场景）。
	ParamAllowRange
	// ParamAllowAny 不检查参数数量（动态参数/鸭子类型）。
	ParamAllowAny
)

func (t Traits) ParamMatchMode() ParamMatchMode {
	switch t.ParamPassing {
	case ParamFixed:
		return ParamReject
	case ParamVariadicSuffix:
		return ParamAllowMin
	case ParamVariadicAny, ParamKeyword:
		return ParamAllowAny
	case ParamDefault:
		return ParamAllowMin
	case ParamMixed:
		return ParamAllowMin
	}
	return ParamAllowAny
}

// KnownLanguages 返回所有已记录特征的语言列表。
func KnownLanguages() []ID {
	out := make([]ID, 0, len(langTraits))
	for id := range langTraits {
		out = append(out, id)
	}
	return out
}
