package cfg

import (
	sitter "github.com/winezer0/codeindex/parser/tsitter"
)

// extractDefUse 遍历单条语句语法子树，按源码顺序提取该语句定义、读取的变量名并去重
// asDef 设为true时以「变量绑定上下文」启动遍历（用于仅做绑定的节点：循环变量、catch捕获参数、模式匹配解构变量）
//
// 嵌套函数字面量视作不透明节点：内部执行时机未知，其内部读写不计入当前语句；
// 但嵌套具名函数会在外层作用域定义该函数名（Python def inner、JS function g），仍会标记为变量定义
func extractDefUse(spec *langSpec, src []byte, n *sitter.Node, asDef bool) (defs, uses []string) {
	x := &duExtractor{spec: spec, src: src, seenDef: map[string]bool{}, seenUse: map[string]bool{}}
	x.walk(n, asDef)
	return x.defs, x.uses
}

// duExtractor 变量定义/使用遍历提取器，缓存已处理变量避免重复
type duExtractor struct {
	spec    *langSpec
	src     []byte
	defs    []string
	uses    []string
	seenDef map[string]bool // 已记录定义变量集合
	seenUse map[string]bool // 已记录读取变量集合
}

// addDef 新增一条变量定义，过滤空名称、下划线匿名变量、重复变量
func (x *duExtractor) addDef(name string) {
	if name == "" || name == "_" || x.seenDef[name] {
		return
	}
	x.seenDef[name] = true
	x.defs = append(x.defs, name)
}

// addUse 新增一条变量读取，过滤空名称、下划线匿名变量、重复变量
func (x *duExtractor) addUse(name string) {
	if name == "" || name == "_" || x.seenUse[name] {
		return
	}
	x.seenUse[name] = true
	x.uses = append(x.uses, name)
}

// walk 递归遍历语法节点；asDef=false为普通读取上下文，true为变量绑定定义上下文
func (x *duExtractor) walk(n *sitter.Node, asDef bool) {
	if n == nil {
		return
	}
	t := n.Type()

	if x.spec.nestedFuncs[t] {
		// A named nested definition binds its name in this scope.
		if nameNode := n.ChildByFieldName("name"); nameNode != nil && x.spec.identKinds[nameNode.Type()] {
			x.addDef(nameNode.Content(x.src))
		}
		return
	}
	if x.spec.skipKinds[t] {
		return
	}
	if x.spec.identKinds[t] {
		if asDef {
			x.addDef(n.Content(x.src))
		} else {
			x.addUse(n.Content(x.src))
		}
		return
	}
	if rule, ok := x.spec.assigns[t]; ok {
		x.handleAssign(n, rule)
		return
	}
	if rule, ok := x.spec.updates[t]; ok {
		x.handleUpdate(n, rule)
		return
	}
	x.walkChildren(n, asDef)
}

// walkChildren 遍历当前节点所有命名子节点，跳过配置指定忽略字段
func (x *duExtractor) walkChildren(n *sitter.Node, asDef bool) {
	t := n.Type()
	skips := x.spec.skipFields[t]
	cnt := int(n.ChildCount())
	for i := 0; i < cnt; i++ {
		c := n.Child(i)
		if c == nil || !c.IsNamed() {
			continue
		}
		if skips != nil {
			if f := n.FieldNameForChild(i); f != "" && skips[f] {
				continue
			}
		}
		x.walk(c, asDef)
	}
}

// handleAssign 处理赋值类语法节点：lhs字段为变量绑定目标，其余子节点按读取上下文遍历
// alsoUse标记复合赋值（+=/-=等），左侧变量同时存在读+写
func (x *duExtractor) handleAssign(n *sitter.Node, rule assignRule) {
	alsoUse := false
	switch rule.mode {
	case augAlways:
		alsoUse = true
	case augIfOp:
		alsoUse = hasAugmentedOperator(n)
	}
	skips := x.spec.skipFields[n.Type()]
	cnt := int(n.ChildCount())
	for i := 0; i < cnt; i++ {
		c := n.Child(i)
		if c == nil || !c.IsNamed() {
			continue
		}
		f := n.FieldNameForChild(i)
		if skips != nil && f != "" && skips[f] {
			continue
		}
		if f == rule.lhsField {
			x.walkLHS(c, alsoUse)
			continue
		}
		// Type annotations and other non-value fields are pruned by
		// skipKinds inside the recursive walk.
		x.walk(c, false)
	}
}

// handleUpdate 处理自增/自减节点（++/--），目标变量同时读、写
func (x *duExtractor) handleUpdate(n *sitter.Node, rule updateRule) {
	var target *sitter.Node
	if rule.field != "" {
		target = n.ChildByFieldName(rule.field)
	}
	if target == nil {
		target = n.NamedChild(0)
	}
	if target != nil {
		x.walkLHS(target, true)
	}
}

// walkLHS 解析赋值左侧目标：
// 1. 单纯标识符：标记定义；复合赋值时同时标记读取
// 2. 解构模式容器：递归遍历内部绑定目标
// 3. 解构带默认值：左侧绑定变量、右侧默认表达式走读取遍历
// 4. 成员访问/数组下标（x.f、x[i]）：仅读取基对象，不生成新变量定义
func (x *duExtractor) walkLHS(n *sitter.Node, alsoUse bool) {
	if n == nil {
		return
	}
	t := n.Type()
	if x.spec.identKinds[t] {
		name := n.Content(x.src)
		x.addDef(name)
		if alsoUse {
			x.addUse(name)
		}
		return
	}
	if x.spec.patternContainers[t] {
		skips := x.spec.skipFields[t]
		cnt := int(n.ChildCount())
		for i := 0; i < cnt; i++ {
			c := n.Child(i)
			if c == nil || !c.IsNamed() {
				continue
			}
			if skips != nil {
				if f := n.FieldNameForChild(i); f != "" && skips[f] {
					continue
				}
			}
			x.walkLHS(c, alsoUse)
			// Default values inside destructuring patterns are
			// handled by the assignment_pattern rule during the
			// recursive walk; nothing extra needed here.
		}
		return
	}
	if rule, ok := x.spec.assigns[t]; ok && t == "assignment_pattern" {
		// Destructuring default: `{a = 1}` — a is a def, 1 is read.
		if l := n.ChildByFieldName(rule.lhsField); l != nil {
			x.walkLHS(l, alsoUse)
		}
		if r := n.ChildByFieldName("right"); r != nil {
			x.walk(r, false)
		}
		return
	}
	// Non-binding target: reads flow normally.
	x.walk(n, false)
}

// hasAugmentedOperator 判断赋值节点是否为复合运算符（+=、&&=等），排除 ==/!=/<=/>= 比较运算符
func hasAugmentedOperator(n *sitter.Node) bool {
	if op := n.ChildByFieldName("operator"); op != nil {
		return op.Type() != "="
	}
	cnt := int(n.ChildCount())
	for i := 0; i < cnt; i++ {
		c := n.Child(i)
		if c == nil || c.IsNamed() {
			continue
		}
		t := c.Type()
		if t == "=" {
			return false
		}
		if len(t) >= 2 && t[len(t)-1] == '=' {
			switch t {
			case "==", "!=", "<=", ">=":
				continue
			}
			return true
		}
	}
	return false
}
