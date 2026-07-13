// Package topics 提供消息队列 Topic 契约提取功能。
package topics

import (
	"regexp"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/parser/memstore"
)

// TopicExtractor 检测发布/订阅模式。
type TopicExtractor struct{}

var _ contracts2.Extractor = (*TopicExtractor)(nil)

// SupportedLanguages 返回支持的语言列表。
func (e *TopicExtractor) SupportedLanguages() []string {
	return []string{"go", "typescript", "javascript", "python"}
}

// Extract 扫描源码中的发布/订阅模式并返回契约。
func (e *TopicExtractor) Extract(filePath string, src []byte, store memstore.Store) []contracts2.Contract {
	lang := contracts2.DetectLanguage(filePath)
	if !srcHasAnyMarker(src, markersByLang[lang]) {
		return nil
	}

	var out []contracts2.Contract
	text := string(src)
	lines := strings.Split(text, "\n")
	fileNodes := store.GetFileNodes(filePath)
	sort.Slice(fileNodes, func(i, j int) bool { return fileNodes[i].StartLine < fileNodes[j].StartLine })

	// 发布方模式
	for _, pat := range publishPatterns {
		if len(pat.langs) > 0 && !contracts2.ContainsString(pat.langs, lang) {
			continue
		}
		for _, m := range pat.re.FindAllStringSubmatchIndex(text, -1) {
			topic := text[m[2]:m[3]]
			lineNum := contracts2.LineAtOffset(lines, m[0])
			symbolID := contracts2.FindEnclosingSymbol(fileNodes, lineNum)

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
		if len(pat.langs) > 0 && !contracts2.ContainsString(pat.langs, lang) {
			continue
		}
		for _, m := range pat.re.FindAllStringSubmatchIndex(text, -1) {
			topic := text[m[2]:m[3]]
			lineNum := contracts2.LineAtOffset(lines, m[0])
			symbolID := contracts2.FindEnclosingSymbol(fileNodes, lineNum)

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

func srcHasAnyMarker(src []byte, markers [][]byte) bool {
	text := string(src)
	for _, m := range markers {
		if strings.Contains(text, string(m)) { return true }
	}
	return false
}

var markersByLang = map[string][][]byte{
	"go":         {[]byte("Publish"), []byte("Subscribe"), []byte("kafka."), []byte("ReaderConfig")},
	"typescript": {[]byte(".publish("), []byte(".subscribe("), []byte("JSON.stringify")},
	"javascript": {[]byte(".publish("), []byte(".subscribe("), []byte("JSON.stringify")},
	"python":     {[]byte(".publish("), []byte(".subscribe("), []byte("producer.")},
}




func init() {
	contracts2.RegisterExtractor(&TopicExtractor{})
}
