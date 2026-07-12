// Package topics 提供消息队列 Topic 契约提取功能。
package topics

import (
	"regexp"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/parser/basetypes"
)

// TopicExtractor 检测发布/订阅模式。
type TopicExtractor struct{}

var _ contracts2.Extractor = (*TopicExtractor)(nil)

// SupportedLanguages 返回支持的语言列表。
func (e *TopicExtractor) SupportedLanguages() []string {
	return []string{"go", "typescript", "javascript", "python"}
}

// Extract 扫描源码中的发布/订阅模式并返回契约。
func (e *TopicExtractor) Extract(filePath string, src []byte, nodes []*basetypes.Node, edges []*basetypes.Edge) []contracts2.Contract {
	lang := detectLanguage(filePath)
	if !srcHasAnyMarker(src, markersByLang[lang]) {
		return nil
	}

	var out []contracts2.Contract
	text := string(src)
	lines := strings.Split(text, "\n")
	fileNodes := filterFileNodes(filePath, nodes)
	sort.Slice(fileNodes, func(i, j int) bool { return fileNodes[i].StartLine < fileNodes[j].StartLine })

	// 发布方模式
	for _, pat := range publishPatterns {
		if len(pat.langs) > 0 && !containsString(pat.langs, lang) {
			continue
		}
		for _, m := range pat.re.FindAllStringSubmatchIndex(text, -1) {
			topic := text[m[2]:m[3]]
			lineNum := lineAtOffset(lines, m[0])
			symbolID := findEnclosingSymbol(fileNodes, lineNum)

			contractID := contracts2.MakeContractID(contracts2.ContractTopic, topic, "", "", pat.broker)
			out = append(out, contracts2.Contract{
				ID:        contractID,
				Type:      contracts2.ContractTopic,
				Role:      contracts2.RoleProvider,
				SymbolID:  symbolID,
				FilePath:  filePath,
				Line:      lineNum,
				Meta:      map[string]any{"topic": topic, "broker": pat.broker},
				Confidence: pat.confidence,
			})
		}
	}

	// 订阅方模式
	for _, pat := range subscribePatterns {
		if len(pat.langs) > 0 && !containsString(pat.langs, lang) {
			continue
		}
		for _, m := range pat.re.FindAllStringSubmatchIndex(text, -1) {
			topic := text[m[2]:m[3]]
			lineNum := lineAtOffset(lines, m[0])
			symbolID := findEnclosingSymbol(fileNodes, lineNum)

			contractID := contracts2.MakeContractID(contracts2.ContractTopic, topic, "", "", pat.broker)
			out = append(out, contracts2.Contract{
				ID:        contractID,
				Type:      contracts2.ContractTopic,
				Role:      contracts2.RoleConsumer,
				SymbolID:  symbolID,
				FilePath:  filePath,
				Line:      lineNum,
				Meta:      map[string]any{"topic": topic, "broker": pat.broker},
				Confidence: pat.confidence,
			})
		}
	}

	return out
}

type topicPattern struct {
	re         *regexp.Regexp
	broker     string
	confidence float64
	langs      []string
}

var publishPatterns = []topicPattern{
	{re: regexp.MustCompile(`kafka\.Message\s*\{.*?Topic:\s*"([^"]+)`), broker: "kafka", confidence: 0.85, langs: []string{"go"}},
	{re: regexp.MustCompile(`\.Publish\(\s*"([^"]+)"`), broker: "rabbitmq", confidence: 0.8, langs: []string{"go"}},
}

var subscribePatterns = []topicPattern{
	{re: regexp.MustCompile(`kafka\.ReaderConfig\s*\{.*?Topic:\s*"([^"]+)`), broker: "kafka", confidence: 0.85, langs: []string{"go"}},
	{re: regexp.MustCompile(`\.Subscribe\(\s*"([^"]+)"`), broker: "rabbitmq", confidence: 0.8, langs: []string{"go"}},
}

var markersByLang = map[string][][]byte{
	"go":         {[]byte("Publish"), []byte("Subscribe"), []byte("kafka."), []byte("ReaderConfig")},
	"typescript": {[]byte(".publish("), []byte(".subscribe("), []byte("JSON.stringify")},
	"javascript": {[]byte(".publish("), []byte(".subscribe("), []byte("JSON.stringify")},
	"python":     {[]byte(".publish("), []byte(".subscribe("), []byte("producer.")},
}

func detectLanguage(filePath string) string {
	switch {
	case strings.HasSuffix(filePath, ".go"): return "go"
	case strings.HasSuffix(filePath, ".ts"), strings.HasSuffix(filePath, ".tsx"): return "typescript"
	case strings.HasSuffix(filePath, ".js"), strings.HasSuffix(filePath, ".jsx"): return "javascript"
	case strings.HasSuffix(filePath, ".py"): return "python"
	}
	return ""
}

func srcHasAnyMarker(src []byte, markers [][]byte) bool {
	text := string(src)
	for _, m := range markers {
		if strings.Contains(text, string(m)) { return true }
	}
	return false
}

func filterFileNodes(filePath string, nodes []*basetypes.Node) []*basetypes.Node {
	var result []*basetypes.Node
	for _, n := range nodes {
		if n != nil && n.FilePath == filePath { result = append(result, n) }
	}
	return result
}

func findEnclosingSymbol(nodes []*basetypes.Node, line int) string {
	var best *basetypes.Node
	for _, n := range nodes {
		if n != nil && n.StartLine <= line && n.EndLine >= line {
			if best == nil || (n.EndLine-n.StartLine) < (best.EndLine-best.StartLine) { best = n }
		}
	}
	if best == nil { return "" }
	if best.QualName != "" { return best.QualName }
	return best.ID
}

func lineAtOffset(lines []string, offset int) int {
	pos := 0
	for i, l := range lines {
		pos += len(l) + 1
		if pos > offset { return i + 1 }
	}
	return len(lines)
}

func containsString(ss []string, s string) bool {
	for _, v := range ss {
		if v == s { return true }
	}
	return false
}

// Ensure sort is used
var _ = sort.Slice
