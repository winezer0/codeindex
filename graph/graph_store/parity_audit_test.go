package graph_store

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// 静态规范一致性校验用例，专门用于管控代码图中节点、边枚举常量冗余废弃问题

// 本次审计检测出6处完全无任何代码引用的孤立枚举常量：
// 5个关联边类型 EdgeKind
// 1个节点类型 NodeKind
//
//	parity_audit_test.go:77: schema-parity audit found 6 orphan kind(s) — wire emitter or remove from schema:
//	       EdgeKind.EdgeCoChange 定义文件 internal\graph\edge_kind.go:432
//	       EdgeKind.EdgeCoveredBy 定义文件 internal\graph\edge_kind.go:237
//	       EdgeKind.EdgeExecutesProcess 定义文件 internal\graph\edge_kind.go:171
//	       EdgeKind.EdgeSemanticallyRelated 定义文件 internal\graph\edge_kind.go:420
//	       EdgeKind.EdgeSimilarTo 定义文件 internal\graph\edge_kind.go:409
//	       NodeKind.KindBuiltin 定义文件 internal\graph\node_kind.go:68

// 图结构定义与提取器一致性审计
//
// graph 包内部定义了约30种节点类型 NodeKind、55种关联边类型 EdgeKind。
// 如果缺少回归防护校验，图结构定义会逐渐腐化：新增常量时配套完整注释，但无人对接数据生成逻辑，
// 该常量会长期残留、失去实际业务用途。历史上曾出现同类问题：KindRelease 常量定义并注释多版本，
// 却没有任何提取器真正生成过该类型节点。
//
// TestSchemaParityAudit 会遍历仓库下全部Go源码（排除工作区目录、第三方依赖vendor、编译产物），
// 强制校验：每一个声明的 NodeKind、EdgeKind 常量，必须在**定义文件之外**至少存在一处代码引用。
//
// 此处“被引用”指：该常量标识符出现在业务源码中，包括解析器、提取器、语义增强器、代码分析器、下游消费逻辑；
// 测试代码内的引用同样生效——覆盖对应消费逻辑的测试，也可证明该类型具备真实业务用途。
//
// 审计失败时，报错信息会列出孤立常量名称，并标注其定义文件，便于后续处理：要么对接数据生成逻辑，要么直接删除废弃常量。
// 预留占位常量（当前已定义、数据生成逻辑在下迭代开发）可加入白名单并标注延期理由，将“遗漏未对接”转为“主动延期规划”。
func TestSchemaParityAudit(t *testing.T) {
	repoRoot, err := findRepoRoot()
	if err != nil {
		t.Fatalf("locate repo root: %v", err)
	}

	declared, err := extractKindDeclarations(filepath.Join(repoRoot, "internal", "parser", "basetypes"))
	if err != nil {
		t.Fatalf("scan declarations: %v", err)
	}
	if len(declared) == 0 {
		t.Fatal("scan returned zero declarations — audit is broken")
	}

	usage, err := scanKindUsage(repoRoot, declared)
	if err != nil {
		t.Fatalf("scan usage: %v", err)
	}

	var orphans []string
	for _, d := range declared {
		if reservedKinds[d.Name] {
			continue
		}
		// "Direct" usage means we found the constant referenced
		// anywhere outside its own declaration file. Mapping-table
		// references inside graph/edge.go (CrossRepoKindFor etc.)
		// count because they prove the constant is reachable from
		// production query paths — the actual emit site can then sit
		// in a resolver or enricher that calls the mapping fn.
		if usage[d.Name] == 0 {
			orphans = append(orphans, formatOrphan(d))
		}
	}
	if len(orphans) > 0 {
		sort.Strings(orphans)
		t.Errorf("schema-parity audit found %d orphan kind(s) — wire emitter or remove from schema:\n\n%s\n\n"+
			"Add to `reservedKinds` in this file with a documented reason if the gap is intentional.",
			len(orphans), strings.Join(orphans, "\n"))
	}
}

// reservedKinds 为显式白名单，用于存放已定义、但刻意暂未实现业务生成逻辑的常量。
// 每条记录都必须附带注释说明原因；不允许因疏漏而遗留在此。
// 对应处理方案：要么补全生成逻辑，要么直接删除该常量定义。
var reservedKinds = map[string]bool{
	// 目前为空：当前所有已定义类型均已配套业务生成逻辑。
	// 后续如需延后实现，需在此添加条目并写明原因。

	// TODO 在代码中调用这些kind
	// EdgeSimilarTo: 代码克隆检测关系边（MinHash + LSH 流程）。
	// 节点元数据 clone_sig 已写入，但全局候选对生成与边合成作为独立
	// pipeline 在后续 sprint 接入，当前仅声明常量与查询路径。
	"EdgeSimilarTo": true,
	// EdgeSemanticallyRelated: 克隆检测后的图谱扩散平滑关系边。
	// 依赖 EdgeSimilarTo 的合成结果，emit 与其同一 pipeline，同步延迟。
	"EdgeSemanticallyRelated": true,
	// EdgeCoChange: 基于 Git 提交历史的文件协同变更关系边。
	// 需要 git log --name-only 的离线统计流程，非索引器主路径产物，
	// emit site 将作为独立 enricher 在下一轮接入。
	"EdgeCoChange": true,
	// EdgeCoveredBy: 函数/方法与测试用例的覆盖率关联边。
	// 依赖外部覆盖率数据（如 go test -coverprofile、lcov），emit site
	// 计划以覆盖率 enricher 形式接入，当前仅保留类型常量。
	"EdgeCoveredBy": true,
	// EdgeExecutesProcess: 函数拉起的外部进程关联边，需从目标为进程
	// 类型节点的 EdgeCalls 自动派生。当前进程节点 emit 尚未就绪，
	// 派生边相应推迟。
	"EdgeExecutesProcess": true,
	// KindBuiltin: 语言内置对象节点。当前以存根 ID 前缀 "builtin::"
	// 方式间接表达，尚未作为正式 NodeKind 由解析器直接 emit；
	// 待多语言统一存根/内置符号模型后切换为真实节点类型。
	"KindBuiltin": true,
}

// kindDecl is a single NodeKind / EdgeKind constant declaration we
// extracted from internal/graph. The Path / Line locate it for the
// failure message so the next sweep knows where to look.
type kindDecl struct {
	Name string
	Kind string // "NodeKind" or "EdgeKind"
	Path string
	Line int
}

// extractKindDeclarations parses every .go file under the given
// directory and returns each `const Name SomeKind = ...` whose RHS
// type is NodeKind or EdgeKind. Anything else is ignored — the audit
// is intentionally scoped to schema kinds.
func extractKindDeclarations(dir string) ([]kindDecl, error) {
	var out []kindDecl
	fset := token.NewFileSet()

	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if err != nil {
			return err
		}
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.CONST {
				continue
			}
			for _, spec := range gen.Specs {
				vs, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}
				typeName, ok := simpleTypeName(vs.Type)
				if !ok {
					continue
				}
				if typeName != "NodeKind" && typeName != "EdgeKind" {
					continue
				}
				for _, ident := range vs.Names {
					pos := fset.Position(ident.NamePos)
					out = append(out, kindDecl{
						Name: ident.Name,
						Kind: typeName,
						Path: path,
						Line: pos.Line,
					})
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// simpleTypeName pulls the identifier name out of a simple type
// expression. Returns false for any expression that isn't a bare
// identifier — qualified names, function types, etc. — because the
// audit only cares about the local NodeKind / EdgeKind types.
func simpleTypeName(expr ast.Expr) (string, bool) {
	id, ok := expr.(*ast.Ident)
	if !ok {
		return "", false
	}
	return id.Name, true
}

// scanKindUsage counts how many references to each declared constant
// exist outside its declaring file. The scanner is regex-based
// (rather than AST-based) because the audit needs to catch every
// reachable mention — including string-literal mappings and test
// fixtures — without paying the parse cost of every .go file in the
// repo. Word-boundary anchors keep "EdgeReads" and "EdgeReadsCol"
// (and "EdgeReadsConfig") distinct.
func scanKindUsage(repoRoot string, declared []kindDecl) (map[string]int, error) {
	declaringFiles := make(map[string]string, len(declared))
	for _, d := range declared {
		declaringFiles[d.Name] = d.Path
	}

	patterns := make(map[string]*regexp.Regexp, len(declared))
	for _, d := range declared {
		// \b doesn't treat _ as a word boundary in Go's regexp, which
		// is exactly what we want — `EdgeReads` must NOT match
		// `EdgeReadsCol`. The regex is anchored by word boundary on
		// both sides.
		patterns[d.Name] = regexp.MustCompile(`\b` + regexp.QuoteMeta(d.Name) + `\b`)
	}

	usage := make(map[string]int, len(declared))

	err := filepath.WalkDir(repoRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			base := d.Name()
			// Skip vendor, build caches, worktrees, eval venvs,
			// transcript dumps — none of those carry production
			// emit sites.
			switch base {
			case ".git", "vendor", "node_modules", ".claude", ".cache",
				".venv", "venv", "build", "dist", "debug":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		// Worktrees can hide a duplicate copy of the source tree
		// under .claude/worktrees/* — already skipped by the .claude
		// directory rule above; defensive double-check.
		slashPath := filepath.ToSlash(path)
		if strings.Contains(slashPath, "/worktrees/") {
			return nil
		}
		// Don't let the audit's own file count as a reference — it
		// names every constant in its failure-message format so a
		// naive regex would mark every kind as "used."
		if strings.HasSuffix(slashPath, "/parity_audit_test.go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil // unreadable files don't fail the audit
		}
		text := stripGoComments(string(data))
		for name, re := range patterns {
			if path == declaringFiles[name] {
				continue
			}
			if re.MatchString(text) {
				usage[name]++
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return usage, nil
}

// findRepoRoot walks up from the test's working directory looking
// for go.mod. Lets the audit run from any package depth — the test
// stays at internal/graph but the scan needs the repo root.
func findRepoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", os.ErrNotExist
		}
		dir = parent
	}
}

func formatOrphan(d kindDecl) string {
	rel := d.Path
	if root, err := findRepoRoot(); err == nil {
		if r, err := filepath.Rel(root, d.Path); err == nil {
			rel = r
		}
	}
	return "  " + d.Kind + "." + d.Name + " (declared at " + rel + ":" + itoa(d.Line) + ")"
}

// stripGoComments removes line and block comments from Go source so
// the usage scan only counts identifiers that actually appear in
// executable code. Without this a constant mentioned in a docstring
// elsewhere in the tree would falsely satisfy the parity audit.
//
// The implementation is intentionally simple — character-level scan
// with a small state machine — because the alternative (full Go
// parsing) is overkill for the audit's needs and slow when invoked
// across every .go file in the repo. Strings (single- and
// double-quoted, plus raw backtick) are preserved verbatim so a
// string literal containing "//" isn't mistaken for a comment.
func stripGoComments(src string) string {
	var b strings.Builder
	b.Grow(len(src))
	const (
		stateCode = iota
		stateLineComment
		stateBlockComment
		stateString
		stateRawString
		stateRune
	)
	state := stateCode
	for i := 0; i < len(src); i++ {
		c := src[i]
		switch state {
		case stateCode:
			switch {
			case c == '/' && i+1 < len(src) && src[i+1] == '/':
				state = stateLineComment
				i++
				b.WriteByte(' ')
			case c == '/' && i+1 < len(src) && src[i+1] == '*':
				state = stateBlockComment
				i++
				b.WriteByte(' ')
			case c == '"':
				state = stateString
				b.WriteByte(c)
			case c == '`':
				state = stateRawString
				b.WriteByte(c)
			case c == '\'':
				state = stateRune
				b.WriteByte(c)
			default:
				b.WriteByte(c)
			}
		case stateLineComment:
			if c == '\n' {
				state = stateCode
				b.WriteByte(c)
			}
		case stateBlockComment:
			if c == '*' && i+1 < len(src) && src[i+1] == '/' {
				state = stateCode
				i++
				b.WriteByte(' ')
			}
		case stateString:
			b.WriteByte(c)
			if c == '\\' && i+1 < len(src) {
				b.WriteByte(src[i+1])
				i++
			} else if c == '"' {
				state = stateCode
			}
		case stateRawString:
			b.WriteByte(c)
			if c == '`' {
				state = stateCode
			}
		case stateRune:
			b.WriteByte(c)
			if c == '\\' && i+1 < len(src) {
				b.WriteByte(src[i+1])
				i++
			} else if c == '\'' {
				state = stateCode
			}
		}
	}
	return b.String()
}

func itoa(n int) string {
	// Tiny helper so the audit file doesn't need strconv just for one
	// formatter. Keeps the import set minimal — easier to read at a
	// glance.
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
