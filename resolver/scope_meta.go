package resolver

import (
	"strings"
)

// 作用域解析元数据键。提取器将这些键填充到调用边与节点 payload 上，使解析器能
// 在回退到通用的目录局部性级联之前，按语言特定的作用域规则（C 文件静态、
// C++ 命名空间 + ADL、Java 外围类 / 静态导入、PHP 命名空间 + parent::/self::）
// 消歧同名符号。
//
// 键名保持简短——百万符号图中每条调用边都会携带它们，每键几字节会快速累积。
const (
	// MetaScopeNamespace 符号所处的全限定命名空间
	// （`std::detail`、`App\Service`、`com.example.foo`）。填充在节点
	// payload（KindFunction / KindMethod / KindType / …）以及调用边
	// （*caller* 的命名空间）上。
	MetaScopeNamespace = "scope_ns"

	// MetaScopeClass —— 类绑定 caller / 定义的外围类名
	// （`User`、`App\Repository\UserRepo`）。
	MetaScopeClass = "scope_class"

	// MetaScopeParentClass 直接父类的名称。设置在继承基类的
	// C++/Java/PHP 类的 KindType 节点上。用于 PHP 的 `parent::method`
	// 解析与 Java 的 super-call 消歧。
	MetaScopeParentClass = "scope_parent"

	// MetaScopeStatic 在具有文件局部链接（file-local linkage）的
	// KindFunction 节点上为 true（C `static void foo()`、无法通过
	// `use function` 访问的 PHP 命名空间函数）。解析器会优先选择定义在
	// caller 所在文件中的 static 候选，而非同名的全局候选。
	MetaScopeStatic = "scope_static"

	// MetaScopeKind 取值为 "unqualified"、"qualified"、"self"、
	// "parent"、"static"、"method" 之一。告诉解析器在某条调用边上应用
	// 哪种作用域解析策略。
	MetaScopeKind = "scope_kind"

	// MetaScopeArgTypes 由 C++ 提取器为 ADL（"Argument-Dependent
	// Lookup"，参数依赖查找）提示的参数类型名逗号分隔列表。每个条目是
	// 一个可能带命名空间的类型（`std::string`、`MyNs::Widget`）；解析器
	// 会遍历每个条目的命名空间，查找名称与该调用匹配的自由函数。
	MetaScopeArgTypes = "scope_arg_types"

	// MetaScopeUseAliases 来自 caller 所在文件中 PHP `use function
	// NS\foo as bar` 声明的 `alias=>target` 对，以分号分隔。解析器会将
	// 对 `bar` 的未解析调用转换为对 `NS\foo` 的搜索，然后才回退到通用
	// 级联。
	MetaScopeUseAliases = "scope_use_aliases"
)

// 各语言的作用域种类常量。当调用点不是普通的非限定标识符时——例如
// `parent::foo()`、`self::foo()`、`Class::staticFoo()` 等——由提取器盖在
// 调用边上。
const (
	ScopeKindUnqualified = "unqualified"
	ScopeKindQualified   = "qualified"
	ScopeKindSelf        = "self"
	ScopeKindParent      = "parent"
	ScopeKindStatic      = "static"
)

// scopeMetaString returns the string value at key in m, or "" if
// missing / wrong type. Tiny accessor that keeps the hot path tidy.
func scopeMetaString(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	v, _ := m[key].(string)
	return v
}

// scopeMetaBool returns the bool value at key in m, or false if
// missing / wrong type.
func scopeMetaBool(m map[string]any, key string) bool {
	if m == nil {
		return false
	}
	v, _ := m[key].(bool)
	return v
}

// scopeArgTypeHints decodes the MetaScopeArgTypes payload into a
// slice of type-name strings (already split, no whitespace). Empty
// when the key is missing or the call has no positional arguments.
func scopeArgTypeHints(m map[string]any) []string {
	raw := scopeMetaString(m, MetaScopeArgTypes)
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := parts[:0]
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		out = append(out, p)
	}
	return out
}

// scopePositionalArgHints decodes MetaScopeArgTypes preserving argument
// positions (unlike scopeArgTypeHints, which drops empties for ADL). A "?"
// placeholder — an argument the extractor could not type — decodes to "" so the
// overload ranker treats that slot as unknown (compatible with any parameter).
func scopePositionalArgHints(m map[string]any) []string {
	raw := scopeMetaString(m, MetaScopeArgTypes)
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, len(parts))
	for i, p := range parts {
		p = strings.TrimSpace(p)
		if p == "?" {
			p = ""
		}
		out[i] = p
	}
	return out
}

// scopeUseAliases decodes the MetaScopeUseAliases payload into a
// map of (local-alias → fully-qualified target). Empty when the file
// has no `use function` declarations.
func scopeUseAliases(m map[string]any) map[string]string {
	raw := scopeMetaString(m, MetaScopeUseAliases)
	if raw == "" {
		return nil
	}
	out := make(map[string]string, 4)
	for _, pair := range strings.Split(raw, ";") {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		eq := strings.IndexByte(pair, '=')
		if eq <= 0 || eq+2 > len(pair) || pair[eq+1] != '>' {
			continue
		}
		alias := strings.TrimSpace(pair[:eq])
		target := strings.TrimSpace(pair[eq+2:])
		if alias == "" || target == "" {
			continue
		}
		out[alias] = target
	}
	return out
}

// splitNamespaceFromQualifiedName splits a possibly-namespaced
// identifier into its (namespace, base) parts. "std::string" →
// "std", "App\Service\Foo" → "App\Service". Returns ""
// namespace for bare identifiers.
func splitNamespaceFromQualifiedName(name string) string {
	if i := strings.LastIndex(name, "::"); i >= 0 {
		return name[:i]
	}
	if i := strings.LastIndex(name, `\`); i >= 0 {
		return name[:i]
	}
	if i := strings.LastIndex(name, "."); i >= 0 {
		return name[:i]
	}
	return ""
}

// splitQualifiedFunctionName splits a fully-qualified function name
// into (namespace, base). Mirrors splitNamespaceFromQualifiedName
// but also returns the base name.
func splitQualifiedFunctionName(name string) (ns, base string) {
	if i := strings.LastIndex(name, "::"); i >= 0 {
		return name[:i], name[i+2:]
	}
	if i := strings.LastIndex(name, `\`); i >= 0 {
		return name[:i], name[i+1:]
	}
	if i := strings.LastIndex(name, "."); i >= 0 {
		return name[:i], name[i+1:]
	}
	return "", name
}
