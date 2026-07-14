// Package entrypoints identifies framework entry points in source files.
//
// Entry points are symbols/files that are only ever invoked by the framework
// runtime, never directly by business code (e.g. Alembic migrations, Next.js
// pages, ASP.NET hosts, Spring controllers). Without marking them, dead-code
// analysis would falsely flag this code as unreachable.
package entrypoints

import (
	"path"
	"slices"
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// Meta tags written to node Meta maps.
const (
	MetaEntryPoint = "entry_point"
	MetaEntryKind  = "entry_point_kind"
)

// Detect runs single-file entry detection. Returns count of marked nodes.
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

func stamp(n *basetypes.Node, kind string) {
	if n.Meta == nil {
		n.Meta = map[string]any{}
	}
	n.Meta[MetaEntryPoint] = true
	n.Meta[MetaEntryKind] = kind
}

func isFnOrMethod(k basetypes.NodeKind) bool {
	return k == basetypes.KindFunction || k == basetypes.KindMethod
}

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

var nextAppSpecialFiles = map[string]bool{
	"page": true, "layout": true, "route": true, "loading": true,
	"error": true, "not-found": true, "template": true,
	"default": true, "global-error": true,
}

var nextEntrySymbols = map[string]bool{
	"getServerSideProps":   true,
	"getStaticProps":       true,
	"getStaticPaths":       true,
	"generateStaticParams": true,
	"generateMetadata":     true,
	"middleware":           true,
}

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

const javaAnnoPrefix = "annotation::java::"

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

func detectJava(nodes []*basetypes.Node, edges []*basetypes.Edge) int {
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
