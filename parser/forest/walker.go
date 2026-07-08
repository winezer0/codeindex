package forest

import (
	"strings"

	"github.com/winezer0/codeindex/parser/basetypes"
	sitter "github.com/winezer0/codeindex/parser/tsitter"
)

// extractByWalker 当语法库未提供 tags.scm 查询脚本时的降级解析方案
// 原理：递归遍历语法树中所有具名节点，通过**节点名称前缀/后缀规则**做启发式匹配
// 适配 Tree-sitter 社区通用命名规范：
// 节点名以 _definition / _declaration / _specifier 结尾，代表各类代码定义节点
//
// 设计思路：采用简易通用逻辑，专门服务于大量无专属查询脚本的长尾语法（约440种）
// 无需为每种语言单独编写查询规则，即可完成基础代码签名提取；
// 若该启发式规则识别效果不佳，可上游补充 tags.scm 脚本，或在内部目录为该语言单独实现定制解析器
func (e *Extractor) extractByWalker(
	root *sitter.Node, src []byte, filePath string, fileNode *basetypes.Node, result *basetypes.ExtractionResult,
) {
	seen := make(map[string]bool)

	var walk func(n *sitter.Node)
	walk = func(n *sitter.Node) {
		if n == nil {
			return
		}
		if kind := classifyKind(e.language, n.Type()); kind != "" {
			if name := nodeName(n, src); name != "" {
				e.emitWalkerNode(filePath, fileNode, kind, name, n, seen, result)
			}
		}
		for i := 0; i < int(n.NamedChildCount()); i++ {
			walk(n.NamedChild(i))
		}
	}
	walk(root)
}

// emitWalkerNode 是适配语法树遍历模式的节点生成方法
// 功能与 emitDefinition 保持一致，区别在于：
// 该方法直接使用原生 sitter.Node 获取位置信息，而非查询捕获节点 CapturedNode
func (e *Extractor) emitWalkerNode(
	filePath string, fileNode *basetypes.Node, kind basetypes.NodeKind, name string,
	n *sitter.Node, seen map[string]bool, result *basetypes.ExtractionResult,
) {
	id := filePath + "::" + name
	if seen[id] {
		return
	}
	seen[id] = true

	startLine := int(n.StartPoint().Row) + 1
	endLine := int(n.EndPoint().Row) + 1

	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID: id, Kind: kind, Name: name,
		FilePath: filePath, StartLine: startLine, EndLine: endLine,
		Language: e.language,
	})
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileNode.ID, To: id, Kind: basetypes.EdgeDefines,
		FilePath: filePath, Line: startLine,
	})
}

// classifyKind 将 Tree-sitter 原生节点类型名，映射为系统标准图节点类型 graph.NodeKind
// 映射逻辑分为两层优先级处理：
//
//  1. 语言专属映射（优先级最高）
//     通过 languageKindMap[语言名][节点类型名] 实现单独适配，专门处理命名不通用的语法库：
//     例：Erlang 使用 fun_decl / function_clause、Haskell 使用 function / signature、
//     Crystal 使用 class_def / method_def 等非标准后缀命名。
//     这类特殊映射通过 dump_kinds_test 工具提前分析语法规则并配置。
//
//  2. 通用后缀匹配（兜底方案）
//     面向绝大多数遵循社区通用命名规范的长尾语法库，
//     匹配 *_definition、*_declaration、*_specifier 这类标准后缀。
//
// 后缀匹配注意顺序：**长规则/更具体的规则优先判断**
// 例如优先匹配 function_declaration，再通用匹配 _declaration，避免短规则误拦截长规则。
func classifyKind(language, t string) basetypes.NodeKind {
	if t == "" {
		return ""
	}
	if perLang, ok := languageKindMap[language]; ok {
		if k, ok := perLang[t]; ok {
			return k
		}
	}

	// 优先匹配方法相关规则
	// 原因：method_*（方法）属于更具体的规则，优先级高于 function_*（普通函数）
	// 避免方法声明被误判为普通函数
	switch {
	case hasAnySuffix(t, "method_definition", "method_declaration", "method_signature", "method_spec"):
		return basetypes.KindMethod
	case hasAnySuffix(t, "function_definition", "function_declaration", "function_signature", "function_spec", "function_item"):
		return basetypes.KindFunction
	case hasAnySuffix(t, "class_definition", "class_declaration", "class_specifier"):
		return basetypes.KindType
	case hasAnySuffix(t, "interface_definition", "interface_declaration"):
		return basetypes.KindInterface
	case hasAnySuffix(t, "trait_definition", "trait_declaration"):
		return basetypes.KindInterface
	case hasAnySuffix(t, "struct_definition", "struct_declaration", "struct_specifier", "struct_item"):
		return basetypes.KindType
	case hasAnySuffix(t, "enum_definition", "enum_declaration", "enum_specifier", "enum_item"):
		return basetypes.KindType
	case hasAnySuffix(t, "union_definition", "union_declaration", "union_specifier"):
		return basetypes.KindType
	case hasAnySuffix(t, "type_definition", "type_declaration", "type_alias_declaration", "type_alias", "type_item"):
		return basetypes.KindType
	case hasAnySuffix(t, "module_definition", "module_declaration", "namespace_definition", "namespace_declaration"):
		return basetypes.KindPackage
	case hasAnySuffix(t, "constant_declaration", "const_declaration", "const_item"):
		return basetypes.KindConstant
	case hasAnySuffix(t, "variable_declaration", "var_declaration"):
		return basetypes.KindVariable
	case hasAnySuffix(t, "field_declaration", "field_definition"):
		return basetypes.KindField
	case hasAnySuffix(t, "macro_definition", "macro_declaration"):
		return basetypes.KindFunction
	}
	return ""
}

// languageKindMap 语言专属节点类型映射表
// 用于存放各语言 Tree-sitter 原生节点类型与项目标准图节点类型的自定义映射规则
// 使用场景：当某门语言的语法节点命名不遵循 *_definition、*_declaration 通用后缀规范，
// 导致通用遍历解析无法识别出任何代码定义时，就需要在此补充对应语言的映射配置
// 配置获取方式：运行配套工具 dump_kinds_test，扫描该语言语法库，提取真实节点名称来完善映射关系
var languageKindMap = map[string]map[string]basetypes.NodeKind{
	"erlang": {
		"fun_decl": basetypes.KindFunction,
		// 以 `-module(名称)` 这类语法为例：对应原生节点类型为 module_attribute
		// 其名称文本存放在子节点 atom 内部，通用名称提取工具 nodeName 无法识别提取
		// 因此该场景不做处理，交由 erlang.go 内部的正则降级规则单独解析
	},
	"haskell": {
		"function":     basetypes.KindFunction,
		"signature":    basetypes.KindFunction,
		"data_type":    basetypes.KindType,
		"newtype":      basetypes.KindType,
		"type_synonym": basetypes.KindType,
		// 上游 tree-sitter-haskell 语法库中，该规则节点名拼写为 type_synomym（本身存在拼写错误）
		// 代码里同时兼容两种写法，不依赖语法库修复该拼写问题
		"type_synomym": basetypes.KindType,
		"class":        basetypes.KindInterface,
		"instance":     basetypes.KindType,
	},
	"crystal": {
		"class_def":  basetypes.KindType,
		"module_def": basetypes.KindType,
		"struct_def": basetypes.KindType,
		"method_def": basetypes.KindMethod,
	},
	"nim": {
		"proc_declaration": basetypes.KindFunction,
		"func_declaration": basetypes.KindFunction,
		"type_declaration": basetypes.KindType,
		// object_declaration、enum_declaration 这类节点会嵌套在 type_declaration（类型声明）节点内部
		// 仅对外层包裹节点生成解析节点，以此避免重复创建冗余节点
	},
	"ada": {
		"function_specification":  basetypes.KindFunction,
		"procedure_specification": basetypes.KindFunction,
	},
	"fortran": {
		"function":           basetypes.KindFunction,
		"function_statement": basetypes.KindFunction,
		"module":             basetypes.KindPackage,
		"module_statement":   basetypes.KindPackage,
	},
	"perl": {
		"function":                         basetypes.KindFunction,
		"subroutine_declaration_statement": basetypes.KindFunction,
	},
	"powershell": {
		"function_statement": basetypes.KindFunction,
		"class_statement":    basetypes.KindType,
	},
	"odin": {
		"procedure_declaration": basetypes.KindFunction,
		"struct_declaration":    basetypes.KindType,
		"package_declaration":   basetypes.KindPackage,
	},
	"cmake": {
		"function_def": basetypes.KindFunction,
		"macro_def":    basetypes.KindFunction,
	},
	"apex": {
		"class_declaration":   basetypes.KindType,
		"method_declaration":  basetypes.KindMethod,
		"trigger_declaration": basetypes.KindFunction,
	},
	"solidity": {
		"contract_declaration":  basetypes.KindType,
		"interface_declaration": basetypes.KindInterface,
		"modifier_definition":   basetypes.KindFunction,
		"event_definition":      basetypes.KindFunction,
		"enum_declaration":      basetypes.KindType,
		"struct_declaration":    basetypes.KindType,
		// function_definition 节点已由 classifyKind 内部通用 *_definition 后缀规则自动匹配处理
	},
	"tact": {
		"trait":            basetypes.KindInterface,
		"contract":         basetypes.KindType,
		"init_function":    basetypes.KindFunction,
		"receive_function": basetypes.KindFunction,
		"storage_function": basetypes.KindFunction,
	},
	"fsharp": {
		"function_or_value_defn": basetypes.KindFunction,
		"named_module":           basetypes.KindPackage,
		"record_type_defn":       basetypes.KindType,
		// type_definition 节点由通用后缀规则统一处理
	},
	"gdscript": {
		"class_name_statement": basetypes.KindType,
	},
	"jinja": {
		"macro_statement": basetypes.KindFunction,
	},
	"twig": {
		"macro_statement": basetypes.KindFunction,
	},
	"rescript": {
		"let_declaration":    basetypes.KindFunction,
		"module_declaration": basetypes.KindPackage,
		"type_declaration":   basetypes.KindType,
	},
	"objc": {
		"class_interface":           basetypes.KindType,
		"class_implementation":      basetypes.KindType,
		"method_declaration":        basetypes.KindMethod,
		"method_definition":         basetypes.KindMethod,
		"implementation_definition": basetypes.KindFunction,
	},
	"al": {
		"codeunit_declaration": basetypes.KindType,
		"table_declaration":    basetypes.KindType,
		"page_declaration":     basetypes.KindType,
		"procedure":            basetypes.KindMethod,
		// AL 语言的 procedure（过程/流程）节点，名称存放在其子节点 identifier 中
		// 同时测试用例里还出现了 attributed_procedure 包裹节点；
		// 以上两种结构最终都指向同一个标识符名称，统一做兼容处理
	},
}

// 检查字符串是否完全等于指定后缀，或以指定后缀结尾
// 遍历传入的多个后缀规则，只要命中任意一个就返回 true，全部不匹配则返回 false
func hasAnySuffix(s string, suffixes ...string) bool {
	for _, suf := range suffixes {
		if s == suf || strings.HasSuffix(s, suf) {
			return true
		}
	}
	return false
}

// nodeName 提取语法节点对应的标识符名称
// 优先读取标准 name 字段；读取失败则在**最多3层子节点**范围内查找类标识符节点
// 无有效名称时返回空字符串（对应匿名函数、无名结构体等场景）
//
// 仅递归向下查找3层节点，用于适配主流嵌套命名结构：
// 例1：Erlang fun_decl → function_clause → atom
// 例2：Nim proc_declaration → symbol_declaration → exported_symbol → identifier
// 限制递归深度可避免极端场景误取函数参数名，保证解析准确性
//
// 类标识符节点范围：包含通用标准节点，以及各语言专属名称节点
// 例如：constant（Ruby/Crystal 类名）、atom（Erlang）、variable（Haskell 绑定名）
// lower_case_identifier / upper_case_identifier（Elm 大小写标识符）等
func nodeName(n *sitter.Node, src []byte) string {
	if name := n.ChildByFieldName("name"); name != nil {
		return strings.TrimSpace(name.Content(src))
	}
	return findFirstNameIn(n, src, 3)
}

// findFirstNameIn 在指定最大递归深度内，查找第一个合法标识符节点并返回其文本内容
// 深度逐层递减，深度耗尽或节点为空则终止查找并返回空字符串
func findFirstNameIn(n *sitter.Node, src []byte, depth int) string {
	if n == nil || depth < 0 {
		return ""
	}
	for i := 0; i < int(n.NamedChildCount()); i++ {
		c := n.NamedChild(i)
		if c == nil {
			continue
		}
		if isIdentifierKind(c.Type()) {
			return strings.TrimSpace(c.Content(src))
		}
		if name := findFirstNameIn(c, src, depth-1); name != "" {
			return name
		}
	}
	return ""
}

// isIdentifierKind 判断当前节点类型是否属于合法标识符/名称节点
// 匹配通用标识符、专用名称节点以及多门语言特有的名称类型
func isIdentifierKind(t string) bool {
	return strings.Contains(t, "identifier") ||
		t == "name" ||
		t == "type_identifier" ||
		t == "constant" ||
		t == "variable" ||
		t == "atom"
}
