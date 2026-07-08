package lang

// DeclParamCount 返回一个函数/方法节点的声明的参数个数。
// 通过遍历该节点的 EdgeParamOf 入边来计数。caller 负责传入图查询函数。
// 返回 -1 表示无法获取参数信息。
//
// Usage:
//
//	paramCount := lang.DeclParamCount(func(id string) []*Edge {
//	    return graph.GetInEdges(id)
//	}, candidateNodeID)
func DeclParamCount(getInEdges func(string) []EdgeCounter, nodeID string) int {
	if nodeID == "" || getInEdges == nil {
		return -1
	}
	count := 0
	for _, e := range getInEdges(nodeID) {
		if e.Kind() == "param_of" {
			count++
		}
	}
	return count
}

// EdgeCounter 是 DeclParamCount 使用的轻量边接口。
// 避免了 DeclParamCount 对 basetypes 的编译依赖。
type EdgeCounter interface {
	Kind() string
}

// CandidatesFilter 是参数过滤的结果。
type CandidatesFilter[T any] struct {
	// Matched 通过参数检查的候选。
	Matched []T
	// MismatchCount 因参数不匹配被排除的候选数。
	MismatchCount int
	// UnknownCount 因无法获取参数信息保留的候选数。
	UnknownCount int
}

// FilterCandidatesByParam 根据语言特性，从候选列表中过滤掉参数个数不匹配的。
//
//   - candidates: 待过滤的候选函数/方法节点 ID 列表。
//   - callArgs: 调用处实参个数（≤ 0 表示未知，跳过检查）。
//   - lang: 语言名称。
//   - getInEdges: 查询入边的函数，用于获取候选的参数个数。
//   - isVariadic: 判断候选是否为变参函数。
//
// 返回过滤后的候选及统计信息。
func FilterCandidatesByParam(
	candidates []string,
	callArgs int,
	langRaw string,
	getInEdges func(string) []EdgeCounter,
	isVariadic func(nodeID string) bool,
) CandidatesFilter[string] {
	if callArgs <= 0 || len(candidates) == 0 {
		return CandidatesFilter[string]{Matched: candidates}
	}

	t := Of(langRaw)

	var out CandidatesFilter[string]
	for _, cid := range candidates {
		declParams := DeclParamCount(getInEdges, cid)
		if declParams < 0 {
			out.UnknownCount++
			out.Matched = append(out.Matched, cid)
			continue
		}

		vari := isVariadic != nil && isVariadic(cid)
		result := t.paramMatch(callArgs, declParams, vari)
		switch result {
		case ParamMatchExact, ParamMatchVariadic, ParamMatchExcess:
			out.Matched = append(out.Matched, cid)
		case ParamMismatch:
			out.MismatchCount++
		}
	}
	return out
}

// LanguageOfFile 通过文件扩展名推测语言。
// 用于无法从 Node.Language 获取语言信息的场景。
// 返回值经过 Normalize。
func LanguageOfFile(path string) ID {
	ext := ""
	for i := len(path) - 1; i >= 0; i-- {
		if path[i] == '.' {
			ext = path[i:]
			break
		}
		if path[i] == '/' || path[i] == '\\' {
			break
		}
	}
	switch ext {
	case ".go":
		return Go
	case ".java":
		return Java
	case ".js", ".jsx", ".mjs", ".cjs":
		return JavaScript
	case ".ts", ".tsx", ".mts", ".cts":
		return TypeScript
	case ".py", ".pyw":
		return Python
	case ".rb", ".rbw":
		return Ruby
	case ".rs":
		return Rust
	case ".c":
		return C
	case ".h":
		return C // 默认 C；C++ 需要内容检测
	case ".cpp", ".cc", ".cxx", ".c++", ".hpp", ".hh", ".hxx":
		return Cpp
	case ".cs":
		return CSharp
	case ".dart":
		return Dart
	case ".kt", ".kts", ".ktm":
		return Kotlin
	case ".php", ".phtml", ".php3", ".php4", ".php5", ".php7", ".phps":
		return PHP
	case ".scala", ".sc":
		return Scala
	case ".groovy", ".gvy", ".gy", ".gsh":
		return Groovy
	case ".swift":
		return Swift
	case ".zig":
		return Zig
	case ".m":
		return ObjC
	}
	return ""
}
