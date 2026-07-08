// Package entrypoints 用于识别各类框架的程序入口点
// 入口点指：仅由框架运行时主动调用、业务代码永远不会直接引用的符号与文件
// 例如 Alembic 数据库迁移脚本、Next.js 页面/路由文件、ASP.NET 宿主启动文件等。
// 若不做标记，调用链遍历逻辑会判定这类代码无法被业务代码触及，产生大量死代码误报。
// 检测完成后会给对应节点打上 Meta["entry_point"]、Meta["entry_point_kind"] 元标签，
// 死代码分析器会将其视作活跃代码根节点，不再误判为无用代码。
package entrypoints

import (
	"path"
	"slices"
	"strings"

	"github.com/winezer0/codeindex/parser/basetypes"
)

// MetaEntryPoint / MetaEntryKind 本包写入节点Meta字典的固定键名，对外导出
// 供死代码分析模块读取判断入口标记
const (
	MetaEntryPoint = "entry_point"
	MetaEntryKind  = "entry_point_kind"
)

// Detect 单文件入口检测主入口
// 读取当前文件解析产出的全部节点、关联边（注解驱动类框架需要依赖边信息），识别框架入口；
// 给文件节点、对应函数/类型符号打上入口标记，返回本次总共标记的节点数量
func Detect(relPath, lang string, nodes []*basetypes.Node, edges []*basetypes.Edge) int {
	slashed := path.Clean(strings.ReplaceAll(relPath, "\\", "/"))
	switch lang {
	case "python":
		return detectAlembic(nodes)
	case "typescript", "javascript":
		return detectNextJS(slashed, nodes)
	case "csharp":
		return detectASPNet(slashed, nodes)
	case "java":
		return detectJava(nodes, edges)
	}
	return 0
}

// stamp 给节点打上框架入口元标记
// kind：区分不同框架入口类型，如 alambic:migration / nextjs:page
func stamp(n *basetypes.Node, kind string) {
	if n.Meta == nil {
		n.Meta = map[string]any{}
	}
	n.Meta[MetaEntryPoint] = true
	n.Meta[MetaEntryKind] = kind
}

// isFnOrMethod 判断节点是否为普通函数/类成员方法
func isFnOrMethod(k basetypes.NodeKind) bool {
	return k == basetypes.KindFunction || k == basetypes.KindMethod
}

// detectAlembic 识别Alembic数据库迁移脚本（Python）
// 判断依据：模块顶层同时定义 upgrade()、downgrade() 两个函数
// 该特征是迁移脚本唯一标识，不受存放目录影响（用户可自定义版本文件夹路径）
func detectAlembic(nodes []*basetypes.Node) int {
	var hasUpgrade, hasDowngrade bool
	for _, n := range nodes {
		switch {
		case n.Kind == basetypes.KindFunction && n.Name == "upgrade":
			hasUpgrade = true
		case n.Kind == basetypes.KindFunction && n.Name == "downgrade":
			hasDowngrade = true
		}
	}
	if !hasUpgrade || !hasDowngrade {
		return 0
	}
	count := 0
	for _, n := range nodes {
		if n.Kind == basetypes.KindFile ||
			(n.Kind == basetypes.KindFunction && (n.Name == "upgrade" || n.Name == "downgrade")) {
			stamp(n, "alembic:migration")
			count++
		}
	}
	return count
}

// nextAppSpecialFiles Next.js App Router 约定特殊文件名映射
var nextAppSpecialFiles = map[string]bool{
	"page": true, "layout": true, "route": true, "loading": true,
	"error": true, "not-found": true, "template": true,
	"default": true, "global-error": true,
}

// nextEntrySymbols Next.js 运行时自动调用的导出函数集合
// 这类函数业务代码不会手动调用，属于纯框架入口
var nextEntrySymbols = map[string]bool{
	"getServerSideProps":   true,
	"getStaticProps":       true,
	"getStaticPaths":       true,
	"generateStaticParams": true,
	"generateMetadata":     true,
	"middleware":           true,
}

// detectNextJS 识别Next.js页面、API路由、App Router特殊文件入口
// App Router依靠固定文件名精准识别，不会匹配普通app/业务目录造成误判
func detectNextJS(relPath string, nodes []*basetypes.Node) int {
	ext := path.Ext(relPath)
	switch ext {
	case ".js", ".jsx", ".ts", ".tsx":
	default:
		return 0
	}
	segs := strings.Split(relPath, "/")
	base := strings.TrimSuffix(path.Base(relPath), ext)

	kind := ""
	switch {
	case slices.Contains(segs, "app") && nextAppSpecialFiles[base]:
		if base == "route" {
			kind = "nextjs:route"
		} else {
			kind = "nextjs:page"
		}
	case slices.Contains(segs, "pages"):
		if slices.Contains(segs, "api") {
			kind = "nextjs:api"
		} else {
			kind = "nextjs:page"
		}
	default:
		return 0
	}

	count := 0
	for _, n := range nodes {
		if n.Kind == basetypes.KindFile {
			stamp(n, kind)
			count++
			continue
		}
		if isFnOrMethod(n.Kind) && nextEntrySymbols[n.Name] {
			stamp(n, kind)
			count++
		}
	}
	return count
}

// detectASPNet 识别ASP.NET宿主启动文件 Program.cs / Startup.cs
// 以及生命周期方法 Main / ConfigureServices / Configure，均由宿主运行时自动调用
func detectASPNet(relPath string, nodes []*basetypes.Node) int {
	switch path.Base(relPath) {
	case "Program.cs", "Startup.cs":
	default:
		return 0
	}
	count := 0
	for _, n := range nodes {
		switch {
		case n.Kind == basetypes.KindFile:
			stamp(n, "aspnet:host")
			count++
		case isFnOrMethod(n.Kind) &&
			(n.Name == "Main" || n.Name == "ConfigureServices" || n.Name == "Configure"):
			stamp(n, "aspnet:host")
			count++
		}
	}
	return count
}

// javaAnnoPrefix Java解析器生成注解节点ID固定前缀，拼接格式 annotation::java::注解名
const javaAnnoPrefix = "annotation::java::"

// javaEntryClassAnnos 存储「类/接口级别注解」到入口类型的映射关系
// 被这类注解修饰的类型会被框架实例化并作为业务执行载体，
// 包含Spring原型注解、JAX-RS资源类、带注解Servlet、WebSocket端点等
var javaEntryClassAnnos = map[string]string{
	"RestController": "spring:controller",
	"Controller":     "spring:controller",
	"Service":        "spring:bean",
	"Component":      "spring:bean",
	"Repository":     "spring:bean",
	"Configuration":  "spring:config",
	"Path":           "jaxrs:resource",
	"WebServlet":     "servlet:endpoint",
	"ServerEndpoint": "websocket:endpoint",
}

// javaEntryMethodAnnos 存储「方法级别注解」到入口类型的映射关系
// 被这类注解修饰的方法会被框架直接调用执行，
// 包含接口请求处理器、组件生命周期回调、定时任务、单元测试用例等；
// 这类方法在业务代码中不存在上层调用方，若不标记会被误判为死代码。
var javaEntryMethodAnnos = map[string]string{
	"RequestMapping":    "spring:handler",
	"GetMapping":        "spring:handler",
	"PostMapping":       "spring:handler",
	"PutMapping":        "spring:handler",
	"DeleteMapping":     "spring:handler",
	"PatchMapping":      "spring:handler",
	"EventListener":     "spring:listener",
	"Scheduled":         "spring:scheduled",
	"Bean":              "spring:bean",
	"PostConstruct":     "lifecycle:init",
	"PreDestroy":        "lifecycle:destroy",
	"Test":              "junit:test",
	"ParameterizedTest": "junit:test",
	"RepeatedTest":      "junit:test",
	"BeforeEach":        "junit:fixture",
	"AfterEach":         "junit:fixture",
	"BeforeAll":         "junit:fixture",
	"AfterAll":          "junit:fixture",
	"GET":               "jaxrs:handler",
	"POST":              "jaxrs:handler",
	"PUT":               "jaxrs:handler",
	"DELETE":            "jaxrs:handler",
	"HEAD":              "jaxrs:handler",
}

// detectJava 通过注解关联边识别Java各类框架入口：
// Spring 组件/请求处理器、JAX-RS 资源、注解式 Servlet、JUnit 测试方法、生命周期回调，以及 JVM 标准 main 入口方法。
// 该函数和基于文件路径检测的逻辑不同：仅给被注解修饰的独立符号打标记，不会直接标记整个文件节点。
// 例如一个 Spring Controller 文件中可能存在真正无用的私有工具辅助方法，
// 只有框架会主动调用的成员才应当被视作活跃代码根节点。
func detectJava(nodes []*basetypes.Node, edges []*basetypes.Edge) int {
	// symbol ID → set of annotation names applied to it.
	annos := map[string]map[string]bool{}
	for _, e := range edges {
		if e.Kind != basetypes.EdgeAnnotated {
			continue
		}
		name, ok := strings.CutPrefix(e.To, javaAnnoPrefix)
		if !ok {
			continue
		}
		if annos[e.From] == nil {
			annos[e.From] = map[string]bool{}
		}
		annos[e.From][name] = true
	}

	count := 0
	for _, n := range nodes {
		switch n.Kind {
		case basetypes.KindType, basetypes.KindInterface:
			for a := range annos[n.ID] {
				if kind, ok := javaEntryClassAnnos[a]; ok {
					stamp(n, kind)
					count++
					break
				}
			}
		case basetypes.KindFunction, basetypes.KindMethod:
			kind := ""
			for a := range annos[n.ID] {
				if k, ok := javaEntryMethodAnnos[a]; ok {
					kind = k
					break
				}
			}
			if kind == "" && n.Name == "main" {
				kind = "java:main"
			}
			if kind != "" {
				stamp(n, kind)
				count++
			}
		}
	}
	return count
}
