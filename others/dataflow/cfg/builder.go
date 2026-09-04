package cfg

import (
	"strings"

	sitter "github.com/winezer0/parser/tsitter"
)

// maxStmtText 限制存储的语句文本最大长度，避免超长单行代码膨胀接口返回数据
const maxStmtText = 120

// frame break/continue 跳转解析栈的单条栈帧
// 循环会入栈带两种跳转目标的帧；部分语言switch中break仅跳出分支，仅填充breakTo
type frame struct {
	label      string
	continueTo *Block
	breakTo    *Block
	isLoop     bool
}

// builder 控制流图构建器核心结构体
// cur 指向接收下一条语句的当前基本块；nil代表上一条语句是终止控制流指令（return/break等），
// 下一条语句会新建不可达块，但仍会提取其变量定义与使用信息
type builder struct {
	spec               *langSpec
	src                []byte
	lineOffset         int
	cfg                *CFG
	cur                *Block
	frames             []frame
	pendingLabel       string
	pendingFallthrough bool
	edgeSeen           map[edgeKey]bool
}

// edgeKey 控制流边唯一标识，用于去重，防止重复创建同一条边
type edgeKey struct {
	from, to int
	label    EdgeLabel
}

// newBlock 创建新基本块，分配自增ID并加入CFG块列表，返回新建块指针
func (b *builder) newBlock(label string) *Block {
	bl := &Block{ID: len(b.cfg.Blocks), Label: label}
	b.cfg.Blocks = append(b.cfg.Blocks, bl)
	return bl
}

// edge 创建一条带标签控制流边，重复边会直接跳过不重复生成
func (b *builder) edge(from, to *Block, label EdgeLabel) {
	if from == nil || to == nil {
		return
	}
	k := edgeKey{from.ID, to.ID, label}
	if b.edgeSeen[k] {
		return
	}
	b.edgeSeen[k] = true
	b.cfg.Edges = append(b.cfg.Edges, Edge{From: from.ID, To: to.ID, Label: label})
}

// moveTo 将当前块与目标块通过顺序边相连，并将目标块设为当前活跃块
func (b *builder) moveTo(bl *Block) {
	if b.cur != nil {
		b.edge(b.cur, bl, LabelSeq)
	}
	b.cur = bl
}

// ensureCur 保证存在可用当前块；若cur为nil则新建一块标记为不可达
func (b *builder) ensureCur() {
	if b.cur == nil {
		b.cur = b.newBlock("unreachable")
	}
}

// pushFrame 入栈跳转解析帧
func (b *builder) pushFrame(f frame) { b.frames = append(b.frames, f) }

// popFrame 弹出栈顶跳转解析帧
func (b *builder) popFrame() { b.frames = b.frames[:len(b.frames)-1] }

// takeLabel 取出外层带标记语句预留的标签，并清空预留标记
func (b *builder) takeLabel() string {
	l := b.pendingLabel
	b.pendingLabel = ""
	return l
}

// record 生成一条合成语句，写入指定起止行、文本、类型，存入CFG全局语句列表与当前块语句列表
func (b *builder) record(startLine, endLine int, text, kind string) *Statement {
	st := &Statement{
		Index:     len(b.cfg.Stmts),
		Block:     b.cur.ID,
		StartLine: startLine + b.lineOffset,
		EndLine:   endLine + b.lineOffset,
		Text:      text,
		Kind:      kind,
	}
	b.cfg.Stmts = append(b.cfg.Stmts, st)
	b.cur.Stmts = append(b.cur.Stmts, st)
	return st
}

// recordNode 根据语法树节点生成语句基础信息，不提取变量Def/Use，由调用方自行填充
func (b *builder) recordNode(n *sitter.Node, kind string) *Statement {
	return b.record(int(n.StartPoint().Row)+1, int(n.EndPoint().Row)+1, stmtText(n, b.src), kind)
}

// addStmt 基于语法树节点生成完整语句，自动提取该语句的变量定义集Defs与使用集Uses
func (b *builder) addStmt(n *sitter.Node, kind string) *Statement {
	if n == nil {
		return nil
	}
	st := b.recordNode(n, kind)
	st.Defs, st.Uses = extractDefUse(b.spec, b.src, n, false)
	return st
}

// leaf 将普通非控制流语句写入当前块
func (b *builder) leaf(n *sitter.Node, kind string) {
	b.ensureCur()
	b.addStmt(n, kind)
}

// stmtText 截取语句首行文本、截断超长内容，多行语句末尾补充省略号
func stmtText(n *sitter.Node, src []byte) string {
	text := n.Content(src)
	if i := strings.IndexByte(text, '\n'); i >= 0 {
		text = text[:i] + " …"
	}
	text = strings.TrimSpace(text)
	if len(text) > maxStmtText {
		text = text[:maxStmtText] + "…"
	}
	return text
}

// buildStmt 处理单条语法树语句节点：控制结构交由语言分发表处理，其余作为普通叶子语句
func (b *builder) buildStmt(n *sitter.Node) {
	if n == nil {
		return
	}
	if n.Type() == "comment" {
		return
	}
	if b.spec.dispatch(b, n) {
		return
	}
	b.leaf(n, "")
}

// buildSeq 遍历节点所有命名子节点，逐个作为语句处理
func (b *builder) buildSeq(n *sitter.Node) {
	for i := 0; i < int(n.NamedChildCount()); i++ {
		if c := n.NamedChild(i); c != nil {
			b.buildStmt(c)
		}
	}
}

// ---------------------------------------------------------------------------
// if / else
// ---------------------------------------------------------------------------
// buildIf 构建标准if-else菱形控制流；else-if嵌套由递归buildStmt自动处理
// init为前置初始化语句，cond为条件表达式，then为真分支，alt为else分支
func (b *builder) buildIf(init, cond, then, alt *sitter.Node) {
	b.ensureCur()
	if init != nil {
		b.buildStmt(init)
	}
	if cond != nil {
		b.addStmt(cond, "cond")
	}
	head := b.cur
	after := b.newBlock("if_end")
	thenBlock := b.newBlock("then")
	b.edge(head, thenBlock, LabelTrue)
	b.cur = thenBlock
	if then != nil {
		b.buildStmt(then)
	}
	if b.cur != nil {
		b.edge(b.cur, after, LabelSeq)
	}
	if alt != nil {
		elseBlock := b.newBlock("else")
		b.edge(head, elseBlock, LabelFalse)
		b.cur = elseBlock
		b.buildStmt(alt)
		if b.cur != nil {
			b.edge(b.cur, after, LabelSeq)
		}
	} else {
		b.edge(head, after, LabelFalse)
	}
	b.cur = after
}

// buildIfChain 适配语法树将elif作为同级alternative节点的语言（Python），链式处理多分支if/elif/else
func (b *builder) buildIfChain(cond, cons *sitter.Node, alts []*sitter.Node) {
	b.ensureCur()
	if cond != nil {
		b.addStmt(cond, "cond")
	}
	head := b.cur
	after := b.newBlock("if_end")
	thenBlock := b.newBlock("then")
	b.edge(head, thenBlock, LabelTrue)
	b.cur = thenBlock
	if cons != nil {
		b.buildStmt(cons)
	}
	if b.cur != nil {
		b.edge(b.cur, after, LabelSeq)
	}
	if len(alts) == 0 {
		b.edge(head, after, LabelFalse)
		b.cur = after
		return
	}
	elseBlock := b.newBlock("else")
	b.edge(head, elseBlock, LabelFalse)
	b.cur = elseBlock
	first := alts[0]
	if first.Type() == "elif_clause" {
		b.buildIfChain(first.ChildByFieldName("condition"), first.ChildByFieldName("consequence"), alts[1:])
	} else {
		// else_clause terminates the chain.
		b.buildStmt(first)
	}
	if b.cur != nil {
		b.edge(b.cur, after, LabelSeq)
	}
	b.cur = after
}

// ---------------------------------------------------------------------------
// loops
// ---------------------------------------------------------------------------
// loopParts 循环结构拆分组件，传入buildLoop构建循环CFG
// 三类循环头部互斥：cond预/后测试循环、headerStmt迭代循环、infinite无限循环
// postTest=true代表do-while后测试循环；elseNode仅Python for/while-else特有，正常走完循环才执行，break会跳过
type loopParts struct {
	init, cond, update, body   *sitter.Node
	headerStmt                 *sitter.Node
	headerStmtOnlyHeaderFields bool
	postTest                   bool
	infinite                   bool
	// elseNode is a Python for/while-else clause. It runs only on a
	// normal (non-break) loop exit, so the builder routes the header's
	// False edge through the else block while `break` jumps past it to
	// a dedicated join block. Nil for every other language.
	elseNode *sitter.Node
}

// buildLoop 根据循环组件组装完整循环控制流图，处理循环头部、循环体、更新语句、continue/break跳转目标
func (b *builder) buildLoop(p loopParts) {
	b.ensureCur()
	if p.init != nil {
		b.buildStmt(p.init)
	}
	label := b.takeLabel()
	if p.postTest {
		bodyBlock := b.newBlock("loop_body")
		b.moveTo(bodyBlock)
		header := b.newBlock("loop_header")
		after := b.newBlock("loop_end")
		b.pushFrame(frame{label: label, continueTo: header, breakTo: after, isLoop: true})
		if p.body != nil {
			b.buildStmt(p.body)
		}
		b.popFrame()
		if b.cur != nil {
			b.edge(b.cur, header, LabelSeq)
		}
		b.cur = header
		if p.cond != nil {
			b.addStmt(p.cond, "cond")
		}
		b.edge(header, bodyBlock, LabelLoopBack)
		b.edge(header, after, LabelFalse)
		b.cur = after
		return
	}
	header := b.newBlock("loop_header")
	b.moveTo(header)
	if p.headerStmt != nil {
		b.addLoopHeaderStmt(p)
	} else if p.cond != nil {
		b.addStmt(p.cond, "cond")
	}
	after := b.newBlock("loop_end")
	bodyBlock := b.newBlock("loop_body")
	// With a for/while-else clause, the normal exit (header False) runs
	// the else before reaching the join, but `break` must skip it.
	// Route break edges at a separate join block; without an else the
	// join is the loop_end itself so behaviour is unchanged.
	breakTarget := after
	if p.elseNode != nil {
		breakTarget = b.newBlock("loop_join")
	}
	if p.infinite {
		b.edge(header, bodyBlock, LabelSeq)
	} else {
		b.edge(header, bodyBlock, LabelTrue)
		b.edge(header, after, LabelFalse)
	}
	var updateBlock *Block
	contTarget := header
	if p.update != nil {
		updateBlock = b.newBlock("loop_update")
		contTarget = updateBlock
	}
	b.pushFrame(frame{label: label, continueTo: contTarget, breakTo: breakTarget, isLoop: true})
	b.cur = bodyBlock
	if p.body != nil {
		b.buildStmt(p.body)
	}
	b.popFrame()
	if updateBlock != nil {
		if b.cur != nil {
			b.edge(b.cur, updateBlock, LabelSeq)
		}
		b.cur = updateBlock
		b.buildStmt(p.update)
		if b.cur != nil {
			b.edge(b.cur, header, LabelLoopBack)
		}
	} else if b.cur != nil {
		b.edge(b.cur, header, LabelLoopBack)
	}
	b.cur = after
	if p.elseNode != nil {
		// The else clause runs on the False (no-break) exit; break
		// edges already bypass it by targeting the join directly.
		b.buildStmt(p.elseNode)
		if b.cur != nil {
			b.edge(b.cur, breakTarget, LabelSeq)
		}
		b.cur = breakTarget
	}
}

// addLoopHeaderStmt 处理for-in迭代循环头部，提取迭代变量定义、可迭代对象读取使用
// headerStmtOnlyHeaderFields为true时仅解析头部字段，不遍历循环体内节点
func (b *builder) addLoopHeaderStmt(p loopParts) {
	n := p.headerStmt
	if !p.headerStmtOnlyHeaderFields {
		b.addStmt(n, "loop")
		return
	}
	defsNode, usesNode := forInHeaderFields(n)
	startLine := int(n.StartPoint().Row) + 1
	endLine := startLine
	if usesNode != nil {
		endLine = int(usesNode.EndPoint().Row) + 1
	}
	text := stmtText(n, b.src)
	st := b.record(startLine, endLine, text, "loop")
	if defsNode != nil {
		defs, _ := extractDefUse(b.spec, b.src, defsNode, true)
		st.Defs = defs
	}
	if usesNode != nil {
		_, uses := extractDefUse(b.spec, b.src, usesNode, false)
		st.Uses = uses
	}
}

// forInHeaderFields 统一提取各类语言for-in头部的变量定义节点、迭代对象读取节点
func forInHeaderFields(n *sitter.Node) (defs, uses *sitter.Node) {
	if l := n.ChildByFieldName("left"); l != nil {
		return l, n.ChildByFieldName("right")
	}
	if p := n.ChildByFieldName("pattern"); p != nil {
		return p, n.ChildByFieldName("value")
	}
	if name := n.ChildByFieldName("name"); name != nil {
		return name, n.ChildByFieldName("value")
	}
	return nil, nil
}

// ---------------------------------------------------------------------------
// jumps
// ---------------------------------------------------------------------------
// findFrame 从栈顶向下匹配break/continue对应的循环/switch栈帧
// needContinue=true时跳过无continue目标的switch帧；带label仅匹配同名标记帧
func (b *builder) findFrame(label string, needContinue bool) *frame {
	for i := len(b.frames) - 1; i >= 0; i-- {
		f := &b.frames[i]
		if needContinue && f.continueTo == nil {
			continue
		}
		if label != "" && f.label != label {
			continue
		}
		return f
	}
	return nil
}

// buildBreak 构建break跳转语句，匹配栈帧跳转至break目标块；无匹配帧直接跳转函数出口
func (b *builder) buildBreak(n *sitter.Node, label string) {
	b.ensureCur()
	b.addStmt(n, "break")
	if f := b.findFrame(label, false); f != nil {
		b.edge(b.cur, f.breakTo, LabelBreak)
	} else {
		// break outside any loop/switch — treat as function exit so
		// the flow graph stays connected.
		b.edge(b.cur, b.cfg.Blocks[b.cfg.Exit], LabelBreak)
	}
	b.cur = nil
}

// buildContinue 构建continue跳转语句，跳转至对应循环头部更新块；无匹配帧跳转函数出口
func (b *builder) buildContinue(n *sitter.Node, label string) {
	b.ensureCur()
	b.addStmt(n, "continue")
	if f := b.findFrame(label, true); f != nil {
		b.edge(b.cur, f.continueTo, LabelContinue)
	} else {
		b.edge(b.cur, b.cfg.Blocks[b.cfg.Exit], LabelContinue)
	}
	b.cur = nil
}

// buildReturn 构建return/throw/raise返回/异常抛出语句，跳转至函数统一出口块
func (b *builder) buildReturn(n *sitter.Node, kind string, label EdgeLabel) {
	b.ensureCur()
	b.addStmt(n, kind)
	b.edge(b.cur, b.cfg.Blocks[b.cfg.Exit], label)
	b.cur = nil
}

// ---------------------------------------------------------------------------
// try / except / finally
// ---------------------------------------------------------------------------
// handlerPart 单个异常捕获分支组件
// headerNode为异常匹配与绑定节点；headerDefs标记该节点标识符属于变量定义（如catch (e)）
type handlerPart struct {
	headerNode *sitter.Node
	headerDefs bool
	bodyNode   *sitter.Node
}

// tryParts try结构完整组件：受保护代码块、多条捕获分支、else分支、finally收尾块
type tryParts struct {
	bodyNode    *sitter.Node
	bodyStmts   []*sitter.Node
	handlers    []handlerPart
	elseNode    *sitter.Node
	finallyNode *sitter.Node
}

// buildTry 构建try异常保护区域控制流
// 保守异常模型：保护区内所有基本块均会生成指向所有catch分支的exception边；
// finally无论正常结束、捕获异常、未捕获异常都会执行
func (b *builder) buildTry(p tryParts) {
	b.ensureCur()
	tryBlock := b.newBlock("try")
	b.moveTo(tryBlock)
	regionStart := tryBlock.ID
	bodyBlock := b.newBlock("try_body")
	b.moveTo(bodyBlock)
	if p.bodyNode != nil {
		b.buildStmt(p.bodyNode)
	}
	for _, st := range p.bodyStmts {
		b.buildStmt(st)
	}
	tryEnd := b.cur
	regionEnd := len(b.cfg.Blocks)
	after := b.newBlock("try_end")
	handlerEnds := make([]*Block, 0, len(p.handlers))
	for _, h := range p.handlers {
		hb := b.newBlock("handler")
		for id := regionStart; id < regionEnd; id++ {
			b.edge(b.cfg.Blocks[id], hb, LabelException)
		}
		b.cur = hb
		if h.headerNode != nil {
			st := b.recordNode(h.headerNode, "catch")
			st.Defs, st.Uses = extractDefUse(b.spec, b.src, h.headerNode, h.headerDefs)
		}
		if h.bodyNode != nil {
			b.buildStmt(h.bodyNode)
		}
		handlerEnds = append(handlerEnds, b.cur)
	}
	mainEnd := tryEnd
	if p.elseNode != nil && tryEnd != nil {
		eb := b.newBlock("try_else")
		b.edge(tryEnd, eb, LabelSeq)
		b.cur = eb
		b.buildStmt(p.elseNode)
		mainEnd = b.cur
	}
	if p.finallyNode != nil {
		fb := b.newBlock("finally")
		if mainEnd != nil {
			b.edge(mainEnd, fb, LabelSeq)
		}
		for _, he := range handlerEnds {
			if he != nil {
				b.edge(he, fb, LabelFinally)
			}
		}
		// An exception that matches no handler (or a handler-less
		// try/finally) still runs the finalizer on its way out, so
		// the protected region always feeds the finally directly.
		for id := regionStart; id < regionEnd; id++ {
			b.edge(b.cfg.Blocks[id], fb, LabelException)
		}
		b.cur = fb
		b.buildStmt(p.finallyNode)
		if b.cur != nil {
			b.edge(b.cur, after, LabelSeq)
		}
	} else {
		if mainEnd != nil {
			b.edge(mainEnd, after, LabelSeq)
		}
		for _, he := range handlerEnds {
			if he != nil {
				b.edge(he, after, LabelSeq)
			}
		}
	}
	b.cur = after
}
