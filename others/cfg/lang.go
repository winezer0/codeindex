package cfg

import (
	"strings"

	sitter "github.com/winezer0/codeindex/parser/tsitter"
)

// assignMode 标记赋值结构在写入变量前是否会先读取该变量
type assignMode int

const (
	augNever  assignMode = iota // 普通赋值/变量声明，仅定义不读取
	augAlways                   // 复合赋值(x += 1)：同时产生定义+读取
	augIfOp                     // 仅当运算符不是单纯"="时，视为复合赋值
)

// assignRule 描述一类赋值语法节点：存储左侧变量字段名、读写模式
type assignRule struct {
	lhsField string
	mode     assignMode
}

// updateRule 描述自增/自减节点，唯一操作目标同时读、写；field为空代表取第一个命名子节点
type updateRule struct {
	field string
}

// param 函数头部解析出的单个入参绑定信息
type param struct {
	name string
	line int
}

// langSpec 单语言规则表，驱动CFG构建与变量Def/Use提取逻辑
// 通用builder负责块、边的通用逻辑；本规范仅定义各语言AST节点形态
type langSpec struct {
	name      string
	grammar   func() *sitter.Language
	classWrap bool // retry parse inside `class __gortexcfg__ { … }`
	dedent    bool // strip common indentation before parsing

	funcKinds map[string]bool
	// dispatch consumes control constructs; returning false makes the
	// builder record the node as a leaf statement.
	dispatch func(b *builder, n *sitter.Node) bool

	identKinds        map[string]bool
	assigns           map[string]assignRule
	updates           map[string]updateRule
	skipFields        map[string]map[string]bool
	skipKinds         map[string]bool
	nestedFuncs       map[string]bool
	patternContainers map[string]bool
	paramSkipFields   map[string]bool
	paramSkipKinds    map[string]bool
}

// bodyOf 定位函数节点的函数体，优先读取body字段；Ruby特殊语法适配无字段的body_statement节点
func (s *langSpec) bodyOf(fn *sitter.Node) *sitter.Node {
	if b := fn.ChildByFieldName("body"); b != nil {
		return b
	}
	if s.name == "ruby" {
		return childOfType(fn, "body_statement")
	}
	return nil
}

// params 收集函数所有入参绑定（包含Go接收者），作为CFG入口块的合成定义语句
func (s *langSpec) params(fn *sitter.Node, src []byte) []param {
	var out []param
	collect := func(container *sitter.Node) {
		if container == nil {
			return
		}
		var walk func(n *sitter.Node)
		walk = func(n *sitter.Node) {
			if s.identKinds[n.Type()] {
				name := n.Content(src)
				if name != "" && name != "_" {
					out = append(out, param{name: name, line: int(n.StartPoint().Row) + 1})
				}
				return
			}
			if s.paramSkipKinds[n.Type()] {
				return
			}
			cnt := int(n.ChildCount())
			for i := 0; i < cnt; i++ {
				c := n.Child(i)
				if c == nil || !c.IsNamed() {
					continue
				}
				if f := n.FieldNameForChild(i); f != "" && s.paramSkipFields[f] {
					continue
				}
				walk(c)
			}
		}
		walk(container)
	}
	if s.name == "go" {
		collect(fn.ChildByFieldName("receiver"))
	}
	if p := fn.ChildByFieldName("parameters"); p != nil {
		collect(p)
	} else if p := fn.ChildByFieldName("parameter"); p != nil {
		// JS arrow functions with a single unparenthesized parameter.
		collect(p)
	}
	return out
}

// specFor 将图语言标识映射到对应语言规则表；不支持的语言返回nil
func specFor(language string) *langSpec {
	switch strings.ToLower(language) {
	case "go", "golang":
		return goSpec
	case "python", "py":
		return pySpec
	case "javascript", "js", "jsx":
		return jsSpec
	case "typescript", "ts":
		return tsSpec
	case "tsx":
		return tsxSpec
	case "java":
		return javaSpec
	case "rust", "rs":
		return rustSpec
	case "ruby", "rb":
		return rubySpec
	}
	return nil
}

// SupportedLanguage 判断Build是否能为该语言构建控制流图
func SupportedLanguage(language string) bool { return specFor(language) != nil }

// childOfType 返回第一个匹配指定类型的命名子节点
func childOfType(n *sitter.Node, kind string) *sitter.Node {
	for i := 0; i < int(n.NamedChildCount()); i++ {
		c := n.NamedChild(i)
		if c != nil && c.Type() == kind {
			return c
		}
	}
	return nil
}

// childrenByField 取出同一字段名下所有子节点（tree-sitter支持同字段重复节点，如Python if的多elif）
func childrenByField(n *sitter.Node, field string) []*sitter.Node {
	var out []*sitter.Node
	cnt := int(n.ChildCount())
	for i := 0; i < cnt; i++ {
		if n.FieldNameForChild(i) == field {
			if c := n.Child(i); c != nil {
				out = append(out, c)
			}
		}
	}
	return out
}
