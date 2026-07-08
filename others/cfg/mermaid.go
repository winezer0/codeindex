package cfg

import (
	"fmt"
	"strings"
)

// mermaidMaxStmts 限制每个基本块在流程图中展示的语句行数上限，避免超长顺序块撑满图表
const mermaidMaxStmts = 8

// Mermaid 将当前函数控制流图渲染为Mermaid流程图字符串
// 入口、出口块使用圆角体育场形状；其余块内部罗列语句。
// 顺序执行边不显示标签；其余控制流标签标注在箭头上。
func (c *CFG) Mermaid() string {
	var b strings.Builder
	b.WriteString("flowchart TD\n")
	for _, bl := range c.Blocks {
		if len(bl.Stmts) == 0 && !c.hasEdgeAt(bl.ID) {
			continue // orphan empty block — noise in the diagram
		}
		switch bl.ID {
		case c.Entry:
			fmt.Fprintf(&b, "    B%d([\"entry%s\"])\n", bl.ID, mermaidStmts(bl, true))
		case c.Exit:
			fmt.Fprintf(&b, "    B%d([\"exit\"])\n", bl.ID)
		default:
			body := mermaidStmts(bl, false)
			if body == "" {
				body = bl.Label
			}
			fmt.Fprintf(&b, "    B%d[\"%s\"]\n", bl.ID, body)
		}
	}
	for _, e := range c.Edges {
		if e.Label == LabelSeq {
			fmt.Fprintf(&b, "    B%d --> B%d\n", e.From, e.To)
		} else {
			fmt.Fprintf(&b, "    B%d -->|%s| B%d\n", e.From, string(e.Label), e.To)
		}
	}
	return b.String()
}

// hasEdgeAt 判断是否存在任意一条边与该块相连（入边/出边）
func (c *CFG) hasEdgeAt(id int) bool {
	for _, e := range c.Edges {
		if e.From == id || e.To == id {
			return true
		}
	}
	return false
}

// mermaidStmts 将块内语句拼接为<br/>换行分隔的文本，用于Mermaid节点展示
// contLine为true时开头空一行，适配entry块格式
func mermaidStmts(bl *Block, contLine bool) string {
	if len(bl.Stmts) == 0 {
		return ""
	}
	parts := make([]string, 0, len(bl.Stmts)+1)
	if contLine {
		parts = append(parts, "")
	}
	for i, st := range bl.Stmts {
		if i == mermaidMaxStmts {
			parts = append(parts, fmt.Sprintf("… +%d more", len(bl.Stmts)-i))
			break
		}
		parts = append(parts, fmt.Sprintf("L%d: %s", st.StartLine, mermaidEscape(st.Text)))
	}
	return strings.Join(parts, "<br/>")
}

// mermaidEscape 转义Mermaid标签内具有语法特殊含义的字符，防止图表渲染错乱
func mermaidEscape(s string) string {
	r := strings.NewReplacer(
		"\"", "#quot;",
		"<", "#lt;",
		">", "#gt;",
		"{", "#123;",
		"}", "#125;",
		"[", "#91;",
		"]", "#93;",
		"|", "#124;",
	)
	return r.Replace(s)
}
