package entrypoints

import (
	"strings"

	"github.com/winezer0/parser/basetypes"
)

type javaDetector struct{}

const javaAnnoPrefix = "annotation::java::"

type javaAnnoRule struct {
	name string
	kind string
}

var javaEntryClassAnnos = []javaAnnoRule{
	{"RestController", "spring:controller"},
	{"Controller", "spring:controller"},
	{"Service", "spring:bean"},
	{"Component", "spring:bean"},
	{"Repository", "spring:bean"},
	{"Configuration", "spring:config"},
	{"Path", "jaxrs:resource"},
	{"WebServlet", "servlet:endpoint"},
	{"ServerEndpoint", "websocket:endpoint"},
}

var javaEntryMethodAnnos = []javaAnnoRule{
	{"RequestMapping", "spring:handler"},
	{"GetMapping", "spring:handler"},
	{"PostMapping", "spring:handler"},
	{"PutMapping", "spring:handler"},
	{"DeleteMapping", "spring:handler"},
	{"PatchMapping", "spring:handler"},
	{"EventListener", "spring:listener"},
	{"Scheduled", "spring:scheduled"},
	{"Bean", "spring:bean"},
	{"PostConstruct", "lifecycle:init"},
	{"PreDestroy", "lifecycle:destroy"},
	{"Test", "junit:test"},
	{"ParameterizedTest", "junit:test"},
	{"RepeatedTest", "junit:test"},
	{"BeforeEach", "junit:fixture"},
	{"AfterEach", "junit:fixture"},
	{"BeforeAll", "junit:fixture"},
	{"AfterAll", "junit:fixture"},
	{"GET", "jaxrs:handler"},
	{"POST", "jaxrs:handler"},
	{"PUT", "jaxrs:handler"},
	{"DELETE", "jaxrs:handler"},
	{"HEAD", "jaxrs:handler"},
}

func (javaDetector) Supports(lang string) bool {
	return supportsLang(lang, "java")
}

func (javaDetector) Detect(input Input) int {
	annos := javaAnnotations(input.Result.Nodes, input.Result.Edges)
	count := 0
	for _, n := range input.Result.Nodes {
		switch n.Kind {
		case basetypes.KindType, basetypes.KindInterface:
			if stampMatching(input, n, annos[n.ID], javaEntryClassAnnos) {
				count++
			}
		case basetypes.KindFunction, basetypes.KindMethod:
			if stampJavaMethod(input, n, annos[n.ID]) {
				count++
			}
		}
	}
	return count
}

func javaAnnotations(nodes []*basetypes.Node, edges []*basetypes.Edge) map[string]map[string]bool {
	namesByID := javaAnnotationNames(nodes)
	out := map[string]map[string]bool{}
	for _, e := range edges {
		if e == nil || e.Kind != basetypes.EdgeAnnotated {
			continue
		}
		name := namesByID[e.To]
		if name == "" {
			name = legacyJavaAnnotationName(e.To)
		}
		if name == "" {
			continue
		}
		if out[e.From] == nil {
			out[e.From] = map[string]bool{}
		}
		out[e.From][name] = true
	}
	return out
}

func javaAnnotationNames(nodes []*basetypes.Node) map[string]string {
	out := map[string]string{}
	for _, n := range nodes {
		if n == nil || n.ID == "" || n.Name == "" {
			continue
		}
		if n.Kind == basetypes.KindType && n.Language == basetypes.LanguageJava && isAnnotationNode(n) {
			out[n.ID] = n.Name
		}
	}
	return out
}

func isAnnotationNode(n *basetypes.Node) bool {
	kind, _ := n.Meta[basetypes.MetaKind].(string)
	synthetic, _ := n.Meta[basetypes.MetaSynthetic].(bool)
	return kind == "annotation" || synthetic
}

func legacyJavaAnnotationName(id string) string {
	name, ok := strings.CutPrefix(id, javaAnnoPrefix)
	if ok {
		return name
	}
	tn := basetypes.ParseToNode(id)
	if tn.NodeKind == basetypes.KindType && tn.Name != "" {
		return tn.Name
	}
	return ""
}

func stampMatching(input Input, n *basetypes.Node, annos map[string]bool, rules []javaAnnoRule) bool {
	marked := false
	for _, rule := range rules {
		if annos[rule.name] && addEntryPoint(input, n, rule.kind) {
			marked = true
		}
	}
	return marked
}

func stampJavaMethod(input Input, n *basetypes.Node, annos map[string]bool) bool {
	marked := stampMatching(input, n, annos, javaEntryMethodAnnos)
	if marked {
		return true
	}
	if n.Name == "main" {
		return addEntryPoint(input, n, "java:main")
	}
	return false
}
