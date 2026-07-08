// Package cfg 按需基于单个函数源码构建过程内控制流图（CFG），并在该图上执行经典 GEN/KILL 到达定值不动点数据流分析
//
// 本包仅在查询阶段按需计算，索引阶段不会执行任何本包逻辑，也不会操作全局代码关系图。
// 调用方传入单个函数源码（通常根据符号行范围从文件中截取）并指定语言，即可获得三类结果：
//
//  1. 基础块集合：每个基础块包含按执行顺序排列的语句，附带语句行区间、每条语句对应的变量定值集/使用集；
//  2. 带类型标记的基础块跳转边：顺序执行 / if真分支 / if假分支 / 循环回跳 / break跳出 / continue继续 / return返回 / switch分支 / 异常抛出 / finally收尾；
//  3. 通过 ReachingDefinitions 得到语句粒度的「定值→使用」关联链：
//     对每一处变量读取，给出所有能沿某条执行路径抵达该读取点的变量定义。
//
// 内置7门语言的控制语句规则表，支持：Go、Python、JavaScript、TypeScript、Java、Rust、Ruby。
// 语法解析复用 parser 包中池化的 tree-sitter 解析器；解析失败的解析器会直接关闭，不会放回池（详见 parser.ParseFile）。
//
// 作用域模型说明：
// 在单个函数内，通过**变量名**追踪定值与使用：
// - 函数入参视为入口基础块的变量定值；
// - 赋值、变量声明、复合赋值操作属于变量定值（def）；
// - 标识符读取属于变量使用（use）。
//
// 嵌套函数字面量（闭包、lambda、内部函数）会被当作不透明节点处理：
// 其函数体执行时机未知，内部的赋值与变量读取都不会归属到外层函数的语句数据流中。
// 读取本函数内从未定义过的名称（全局变量、包级符号），不会生成任何定值到使用的关联链。
package cfg

import (
	"errors"
	"fmt"
	"strings"

	"github.com/winezer0/codeindex/parser/prequery"
	sitter "github.com/winezer0/codeindex/parser/tsitter"
)

// EdgeLabel 区分两个基本块之间控制流边的类型
type EdgeLabel string

const (
	LabelSeq       EdgeLabel = "seq"       // 顺序执行
	LabelTrue      EdgeLabel = "true"      // 条件判断为真分支
	LabelFalse     EdgeLabel = "false"     // 条件判断为假分支
	LabelLoopBack  EdgeLabel = "loop_back" // 循环回到头部
	LabelBreak     EdgeLabel = "break"     // break跳出循环
	LabelContinue  EdgeLabel = "continue"  // continue进入下一轮循环
	LabelReturn    EdgeLabel = "return"    // 函数返回
	LabelCase      EdgeLabel = "case"      // switch分支case
	LabelException EdgeLabel = "exception" // 异常抛出跳转
	LabelFinally   EdgeLabel = "finally"   // finally代码块跳转
)

// Statement 一条可执行语句（或合成伪语句：参数绑定、分支条件、case标签），归属某个基本块
// 行号从1开始计数，已叠加Options.LineOffset偏移，调用方传入函数代码片段时，行号自动映射为文件全局绝对行号
type Statement struct {
	Index     int      `json:"index"`          // 语句全局序号
	Block     int      `json:"block"`          // 所属基本块ID
	StartLine int      `json:"start_line"`     // 起始行（文件绝对行）
	EndLine   int      `json:"end_line"`       // 结束行（文件绝对行）
	Text      string   `json:"text"`           // 语句原始文本
	Kind      string   `json:"kind,omitempty"` // 语句类型标识
	Defs      []string `json:"defs,omitempty"` // 本条语句定义的变量名集合
	Uses      []string `json:"uses,omitempty"` // 本条语句读取使用的变量名集合
}

// Block 基本块：连续无分支的最长语句序列，仅在块末尾发生控制流跳转
type Block struct {
	ID    int
	Label string
	Stmts []*Statement
}

// Edge 带类型标签的一条控制流跳转边
type Edge struct {
	From  int       `json:"from"`  // 源块ID
	To    int       `json:"to"`    // 目标块ID
	Label EdgeLabel `json:"label"` // 跳转类型标签
}

// CFG 单函数完整控制流图
// Blocks[Entry] 为入口块，存放合成的函数入参定义语句；Blocks[Exit] 为空汇点块，所有return、函数自然结束的边都指向它
type CFG struct {
	FuncName string       // 函数名
	Language string       // 源码语言标识
	Entry    int          // 入口基本块ID
	Exit     int          // 出口汇点块ID
	Blocks   []*Block     // 所有基本块列表
	Edges    []Edge       // 全部控制流边
	Stmts    []*Statement // 全局平铺所有语句，方便按行快速检索
}

// Options 控制Build构建CFG的可选配置参数
type Options struct {
	// LineOffset 叠加到片段内所有1基行号上，使CFG输出文件全局绝对行号
	// 若源码是从完整文件截取的函数片段，传入函数起始行-1
	LineOffset int
	// FuncName 手动覆盖从AST中解析出的函数名称
	FuncName string
}

// Build 将传入源码解析为指定语言的单个函数，并构建其控制流图
// src必须包含/以单个函数/方法定义开头；会取语法树中第一个函数类节点作为目标函数
// 部分语言的类方法无法独立解析（Java、JS/TS类内方法），会自动用合成class包装后重试解析
func Build(src []byte, language string, opts Options) (*CFG, error) {
	spec := specFor(language)
	if spec == nil {
		return nil, fmt.Errorf("cfg: unsupported language %q", language)
	}
	prepared := src
	if spec.dedent {
		prepared = dedent(src)
	}

	tree, err := prequery.ParseFile(prepared, spec.grammar())
	if err != nil {
		return nil, fmt.Errorf("cfg: parse: %w", err)
	}
	fn := findFuncRoot(tree.RootNode(), spec)
	wrapOffset := 0
	if fn == nil && spec.classWrap {
		tree.Close()
		wrapped := append([]byte("class __gortexcfg__ {\n"), prepared...)
		wrapped = append(wrapped, []byte("\n}")...)
		tree, err = prequery.ParseFile(wrapped, spec.grammar())
		if err != nil {
			return nil, fmt.Errorf("cfg: parse (wrapped): %w", err)
		}
		fn = findFuncRoot(tree.RootNode(), spec)
		wrapOffset = -1
		prepared = wrapped
	}
	defer tree.Close()
	if fn == nil {
		return nil, errors.New("cfg: no function definition found in source")
	}

	c := &CFG{Language: spec.name, FuncName: opts.FuncName}
	if c.FuncName == "" {
		if nameNode := fn.ChildByFieldName("name"); nameNode != nil {
			c.FuncName = nameNode.Content(prepared)
		}
	}

	b := &builder{
		spec:       spec,
		src:        prepared,
		lineOffset: opts.LineOffset + wrapOffset,
		cfg:        c,
		edgeSeen:   map[edgeKey]bool{},
	}
	entry := b.newBlock("entry")
	exit := b.newBlock("exit")
	c.Entry, c.Exit = entry.ID, exit.ID

	// Parameters become block-0 definitions: one synthetic statement
	// per parameter so every chain points at its own binding site.
	b.cur = entry
	for _, p := range spec.params(fn, prepared) {
		st := b.record(p.line, p.line, p.name, "param")
		st.Defs = []string{p.name}
	}

	body := spec.bodyOf(fn)
	if body == nil {
		// A bodiless declaration (interface method, abstract method)
		// still yields a degenerate-but-valid CFG.
		b.edge(entry, exit, LabelSeq)
		return c, nil
	}

	first := b.newBlock("body")
	b.edge(entry, first, LabelSeq)
	b.cur = first
	b.buildStmt(body)
	if b.cur != nil {
		b.edge(b.cur, exit, LabelSeq)
	}
	return c, nil
}

// findFuncRoot 广度优先遍历语法树，返回第一个函数类型节点
// 存在函数嵌套时，取最外层定义作为目标函数
func findFuncRoot(root *sitter.Node, spec *langSpec) *sitter.Node {
	if root == nil {
		return nil
	}
	queue := []*sitter.Node{root}
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		if spec.funcKinds[n.Type()] {
			return n
		}
		for i := 0; i < int(n.NamedChildCount()); i++ {
			if c := n.NamedChild(i); c != nil {
				queue = append(queue, c)
			}
		}
	}
	return nil
}

// dedent 移除所有非空行最长公共前置空白缩进
// 用于对缩进敏感语言（Python）：从类内截取的方法片段会丢失外层缩进，直接解析会报缩进语法错误
func dedent(src []byte) []byte {
	lines := strings.Split(string(src), "\n")
	prefix := ""
	first := true
	for _, ln := range lines {
		if strings.TrimSpace(ln) == "" {
			continue
		}
		indent := ln[:len(ln)-len(strings.TrimLeft(ln, " \t"))]
		if first {
			prefix = indent
			first = false
			continue
		}
		for !strings.HasPrefix(ln, prefix) {
			prefix = prefix[:len(prefix)-1]
		}
		if prefix == "" {
			return src
		}
	}
	if prefix == "" {
		return src
	}
	for i, ln := range lines {
		lines[i] = strings.TrimPrefix(ln, prefix)
	}
	return []byte(strings.Join(lines, "\n"))
}

// StatementAt 根据文件绝对行号、待查找定义变量名，返回覆盖该行且定义该变量的语句；无匹配返回nil
// 供数据流精细化分析层使用，用于将全局图绑定节点锚定到CFG语句粒度
func (c *CFG) StatementAt(line int, definedVar string) *Statement {
	var best *Statement
	for _, st := range c.Stmts {
		if line < st.StartLine || line > st.EndLine {
			continue
		}
		found := false
		for _, d := range st.Defs {
			if d == definedVar {
				found = true
				break
			}
		}
		if !found {
			continue
		}
		// Prefer the tightest span when statements nest (loop
		// headers cover their condition line, etc.).
		if best == nil || (st.EndLine-st.StartLine) < (best.EndLine-best.StartLine) {
			best = st
		}
	}
	return best
}
