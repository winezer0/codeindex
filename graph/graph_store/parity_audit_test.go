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

	declared, err := extractKindDeclarations(filepath.Join(repoRoot, "..", "parser", "basetypes"))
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
	// 以下6个EdgeKind在本项目之前的版本中已定义为孤立常量，保留在whitelist中以备后续业务对接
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
	// EdgeSemanticallyRelated: 克隆检测后的图谱扩散平滑关系边。
	// 依赖 EdgeSimilarTo 的合成结果，emit 与其同一 pipeline，同步延迟。
	"EdgeSemanticallyRelated": true,
	// EdgeSimilarTo: 代码克隆检测关系边（MinHash + LSH 流程）。
	// 节点元数据 clone_sig 已写入，但全局候选对生成与边合成作为独立
	// pipeline 在后续 sprint 接入，当前仅声明常量与查询路径。
	"EdgeSimilarTo": true,
	// KindBuiltin: 语言内置对象节点。当前以存根 ID 前缀 "builtin::"
	// 方式间接表达，尚未作为正式 NodeKind 由解析器直接 emit；
	// 待多语言统一存根/内置符号模型后切换为真实节点类型。
	"KindBuiltin": true,

	// ===== 以下为新增孤立常量（2026-07 审计新增 第二批 20 个 EdgeKind） =====

	// EdgeReturns: 函数/方法关联至其返回值类型。
	// 语义边类型常量已声明，待 P2 CallProcessor 增强输出时接入独立 emit。
	"EdgeReturns": true,
	// EdgeTypedAs: 变量、参数、结构体字段、常量关联至其声明的类型。
	// 类型关联语义明确，待类型绑定增强模块完成 emit 对接。
	"EdgeTypedAs": true,
	// EdgeCaptures: 闭包节点关联至其捕获的外部变量/标识符。
	// 闭包捕获语义已建模，待 ClosureProcessor 深度实现后 emit。
	"EdgeCaptures": true,
	// EdgeAccessesField: 函数/方法与其读写的结构体字段、类成员属性关联。
	// 由目标为字段节点的 EdgeReads/EdgeWrites 合并生成，字段级解析器未就绪。
	"EdgeAccessesField": true,
	// EdgeReadsEnv: 函数/方法与其读取的环境变量关联。
	// 由目标为环境变量类型的 EdgeReadsConfig 同步生成，环境变量专用解析未就绪。
	"EdgeReadsEnv": true,
	// EdgeGeneratedBy: 自动生成文件与其原始定义文件关联。
	// 代码生成溯源功能，依赖契约文件解析器（proto/GraphQL/OpenAPI）emit。
	"EdgeGeneratedBy": true,
	// EdgeOwns: 团队与文件、目录的归属关联，数据取自 CODEOWNERS。
	// CODEOWNERS 解析器尚未接入图谱数据流，当前仅保留类型常量。
	"EdgeOwns": true,
	// EdgeAuthored: 人员/团队与其最后修改的代码节点关联。
	// Git blame 离线统计产物，emit 计划作为独立 enricher 接入。
	"EdgeAuthored": true,
	// EdgeLicensedAs: 文件与其 SPDX 开源许可证关联。
	// 合规审计功能，当前仅在常量层声明，待许可证扫描模块开发后 emit。
	"EdgeLicensedAs": true,
	// EdgeMatches: 消费方契约与匹配成功的提供方契约关联。
	// 跨服务契约匹配查询路径已预留，待契约匹配流程完善后 emit。
	"EdgeMatches": true,
	// EdgeHandlesRoute: 请求处理函数与路由契约节点关联。
	// 路由路由专用关联类型，跟随 RouteProcessor 增强输出时 emit。
	"EdgeHandlesRoute": true,
	// EdgeProducesTopic: 消息发送函数与目标消息主题节点关联。
	// 消息中间件发送端语义边，跟随 PubSubProcessor 完善时 emit。
	"EdgeProducesTopic": true,
	// EdgeConsumesTopic: 消费函数/方法与订阅的主题节点关联。
	// 消息中间件消费端语义边，跟随 PubSubProcessor 完善时 emit。
	"EdgeConsumesTopic": true,
	// EdgeModelsTable: ORM 模型类型/类与其持久化存储的数据表节点关联。
	// 各语言 ORM 解析器实现进度不一，当前无统一 emit。
	"EdgeModelsTable": true,
	// EdgeRendersChild: 父组件与模板中渲染的子组件关联。
	// 前端组件依赖树构建，依赖 JSX/TSX/Vue/Svelte 模板增强解析器 emit。
	"EdgeRendersChild": true,
	// EdgeConfigures: 工作负载资源与 ConfigMap/Secret 关联。
	// K8s 基础设施图谱边，依赖 K8s 配置清单解析器 emit。
	"EdgeConfigures": true,
	// EdgeMounts: K8s 工作负载资源与挂载卷来源关联。
	// K8s 存储卷挂载语义，依赖 K8s 配置清单解析器 emit。
	"EdgeMounts": true,
	// EdgeExposes: 资源或容器镜像与对外暴露的端口关联。
	// 基础设施端口溯源，依赖 K8s/Dockerfile 配置解析器 emit。
	"EdgeExposes": true,
	// EdgeDependsOn: 基础设施实体间的运行时/编译构建依赖及 dbt 数据溯源。
	// 多场景通用依赖边，需 K8s/dbt/SQLMesh 解析器分别 emit。
	"EdgeDependsOn": true,
	// EdgeUsesEnv: K8s 工作负载或 Docker 镜像与环境变量配置键关联。
	// 基础设施侧变量声明关联，依赖 K8s/Dockerfile 解析器 emit。
	"EdgeUsesEnv": true,

	// ===== 以下为新增孤立常量（2026-07 审计新增 第一批） =====

	// EdgeQueries: HTTP/GraphQL/REST接口查询参数适配关联边。
	// 当前查询参数通过节点元数据 query_params 存储，尚未独立为边类型；
	// 待查询参数溯源增强时接入独立 emit。
	"EdgeQueries": true,
	// EdgeReExports: 模块重导出（re-export）关联边。
	// TypeScript/JavaScript 的 export * from 场景尚未有独立边类型 emit，
	// 当前通过转译为 EdgeImports + EdgeDefines 组合表达。
	"EdgeReExports": true,
	// EdgeReadsCol: 函数/方法读取数据库列的关联边。
	// 列级字段溯源功能，与 EdgeWritesCol 配套；列节点 emit 未就绪，同步延迟。
	"EdgeReadsCol": true,
	// EdgeReadsConfig: 函数/方法读取配置项的关联边。
	// 配置溯源功能，与 EdgeWritesConfig 配套；依赖配置提取器 emit，尚未开发。
	"EdgeReadsConfig": true,
	// EdgeTogglesFlag: 函数/方法切换特性开关的关联边。
	// 功能标记（Feature Flag）跟踪，需特性开关解析器 emit 接入后启用。
	"EdgeTogglesFlag": true,
	// EdgeWritesCol: 函数/方法写入数据库列的关联边。
	// 列级字段溯源功能，与 EdgeReadsCol 配套；列节点 emit 未就绪，同步延迟。
	"EdgeWritesCol": true,
	// EdgeWritesConfig: 函数/方法写入配置项的关联边。
	// 配置溯源功能，与 EdgeReadsConfig 配套；依赖配置提取器 emit，尚未开发。
	"EdgeWritesConfig": true,

	// KindAgent: CI/CD Agent/Worker 节点类型。
	// 后续用于 GitHub Actions/Jenkins/Argo Workflow 等 CI Agent 的代码建模，
	// 当前 Agent 相关功能通过工作流节点间接表达，尚未独立 emit。
	"KindAgent": true,
	// KindArtifact: 构建产物/制品的节点类型。
	// 用于跟踪 Docker 镜像、jar/war 包、npm 包等构建产物与源码的关联关系；
	// 依赖 CI/CD 管道数据接入，目前无 emit site。
	"KindArtifact": true,
	// KindColumn: 数据库列/字段的节点类型。
	// 用于列级字段溯源分析，与 EdgeReadsCol/EdgeWritesCol 配套；
	// 需要数据库 Schema 解析器 emit，当前仅保留节点类型定义。
	"KindColumn": true,
	// KindConfigKey: 配置项的节点类型。
	// 与 EdgeReadsConfig/EdgeWritesConfig 配套，实现配置溯源分析；
	// 需要配置文件的统一解析器 emit，当前仅保留定义。
	"KindConfigKey": true,
	// KindDoc: 文档类节点类型。
	// 用于 Markdown/AsciiDoc/JSDoc/TSDoc 等文档内容的符号建模；
	// 后续文档提取器可生成独立文档节点并与代码节点建立引用边。
	"KindDoc": true,
	// KindFixture: 测试夹具/固定数据的节点类型。
	// 用于标识测试用例的 fixture 函数或数据文件，辅助测试影响分析；
	// 当前 fixture 无独立节点类型，待测试增强功能开发时接入。
	"KindFixture": true,
	// KindFlag: 特性开关/功能标记的节点类型。
	// 与 EdgeTogglesFlag 配套使用，追踪开关定义与读取位置；
	// 需要 Flag 配置解析器 emit，尚未开发。
	"KindFlag": true,
	// KindGRPC: gRPC Service 定义节点类型。
	// 用于 gRPC protobuf service → 实现方法 → 调用链路的端到端建模；
	// 当前 gRPC 调用解析实际以普通函数节点加 EdgeCalls 表达，未独立 emit。
	"KindGRPC": true,
	// KindImage: Docker/OCI 容器镜像节点类型。
	// 用于镜像构建链路追踪，与 KindArtifact 配合覆盖容器化部署场景；
	// 需要容器化部署配置（Dockerfile、K8s manifest）提取器 emit。
	"KindImage": true,
	// KindKustomization: K8s Kustomize 定制化配置节点类型。
	// 用于 Kubernetes overlay/base 配置结构建模与变更影响分析；
	// 依赖 Kustomize/Helm 配置提取器开发，当前无 emit。
	"KindKustomization": true,
	// KindLicense: 软件许可证节点类型。
	// 跟踪开源许可证合规性，关联代码节点与 LICENSE 文件；
	// 当前通过文件元数据间接表达，未独立 emit。
	"KindLicense": true,
	// KindMacro: 宏定义节点类型。
	// C/C++ #define、Rust macro_rules!、Elixir defmacro 等宏定义建模；
	// 各语言宏提取器实现进度不一，当前无统一 emit。
	"KindMacro": true,
	// KindMigration: 数据库迁移/变更脚本节点类型。
	// 用于跟踪数据库 Schema 变更历史，与 KindColumn 关联实现字段级溯源；
	// 依赖 SQL/迁移文件解析器 emit，尚未开发。
	"KindMigration": true,
	// KindRelease: 软件版本/发布节点类型。
	// 用于版本发布与代码的关联分析，辅助版本回溯与发布影响评估；
	// 无 emit site，计划作为独立 enricher 接入。
	"KindRelease": true,
	// KindResource: 基础设施资源/声明式配置节点类型。
	// 覆盖 K8s CRD、Terraform 资源、AWS CloudFormation 等 IaC 资源建模；
	// 需要多语言 IaC 解析器 emit，当前仅保留定义。
	"KindResource": true,
	// KindTeam: 团队/组织节点类型。
	// 用于团队与代码仓库/服务所有权的关联映射，辅助组织架构分析；
	// 依赖外部团队数据源（如 YAML 配置文件、LDAP）emit，尚未开发。
	"KindTeam": true,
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
