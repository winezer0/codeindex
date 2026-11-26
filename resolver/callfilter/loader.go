package callfilter

import (
	"bytes"
	"embed"
	"encoding/hex"
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/winezer0/parser/basetypes"
	"gopkg.in/yaml.v3"

	"github.com/winezer0/parser/contenthash"
)

//go:embed rules/*.yaml
var ruleFiles embed.FS
var embeddedFingerprint struct {
	once  sync.Once
	value string
}

// EmbeddedFingerprint identifies the exact embedded resolver rule content.
func EmbeddedFingerprint() string {
	embeddedFingerprint.once.Do(func() {
		data, err := ruleFiles.ReadFile("rules/low_value_calls.yaml")
		if err != nil {
			embeddedFingerprint.value = "unavailable"
			return
		}
		digest := contenthash.Sum256(data)
		embeddedFingerprint.value = hex.EncodeToString(digest[:])
	})
	return embeddedFingerprint.value
}

type ruleDocument struct {
	Version int    `yaml:"version"`
	Rules   []rule `yaml:"rules"`
}
type rule struct {
	ID       string   `yaml:"id"`
	Language string   `yaml:"language"`
	Layer    string   `yaml:"layer"`
	Package  string   `yaml:"package"`
	Symbols  []string `yaml:"symbols"`
	Reason   string   `yaml:"reason"`
}

var embeddedRules struct {
	once   sync.Once
	filter *Filter
	err    error
}

// LoadEmbedded loads and validates the compiled-in filtering rules once.
func LoadEmbedded() (*Filter, error) {
	embeddedRules.once.Do(func() {
		data, err := ruleFiles.ReadFile("rules/low_value_calls.yaml")
		if err != nil {
			embeddedRules.err = fmt.Errorf("read embedded call filter rules: %w", err)
			return
		}
		embeddedRules.filter, embeddedRules.err = parseRules(data)
	})
	return embeddedRules.filter, embeddedRules.err
}
func parseRules(data []byte) (*Filter, error) {
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	var document ruleDocument
	if err := decoder.Decode(&document); err != nil {
		return nil, fmt.Errorf("parse embedded call filter rules: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("parse embedded call filter rules: multiple documents are not supported")
		}
		return nil, fmt.Errorf("parse embedded call filter rules: %w", err)
	}
	if document.Version != 1 {
		return nil, fmt.Errorf("unsupported call filter rule version %d", document.Version)
	}
	index := make(map[string]map[basetypes.SystemLayer]map[string]map[string]Match)
	seenIDs := make(map[string]struct{}, len(document.Rules))
	for _, item := range document.Rules {
		if err := validateRule(item, seenIDs); err != nil {
			return nil, err
		}
		language := strings.TrimSpace(item.Language)
		layer := basetypes.SystemLayer(strings.TrimSpace(item.Layer))
		packageName := strings.TrimSpace(item.Package)
		if index[language] == nil {
			index[language] = make(map[basetypes.SystemLayer]map[string]map[string]Match)
		}
		if index[language][layer] == nil {
			index[language][layer] = make(map[string]map[string]Match)
		}
		if index[language][layer][packageName] == nil {
			index[language][layer][packageName] = make(map[string]Match)
		}
		for _, symbol := range item.Symbols {
			symbol = strings.TrimSpace(symbol)
			if _, exists := index[language][layer][packageName][symbol]; exists {
				return nil, fmt.Errorf("duplicate call filter target %s/%s/%s", language, packageName, symbol)
			}
			index[language][layer][packageName][symbol] = Match{RuleID: item.ID, Reason: item.Reason}
		}
	}
	return NewFilter(index), nil
}
func validateRule(item rule, seenIDs map[string]struct{}) error {
	item.ID = strings.TrimSpace(item.ID)
	item.Language = strings.TrimSpace(item.Language)
	item.Layer = strings.TrimSpace(item.Layer)
	item.Package = strings.TrimSpace(item.Package)
	item.Reason = strings.TrimSpace(item.Reason)
	if item.ID == "" || item.Language == "" || item.Layer == "" || item.Reason == "" || len(item.Symbols) == 0 {
		return fmt.Errorf("call filter rule has an empty required field: %q", item.ID)
	}
	if item.Layer != string(basetypes.SystemLayerBuiltin) && item.Layer != string(basetypes.SystemLayerStdlib) && item.Layer != string(basetypes.SystemLayerCommon) {
		return fmt.Errorf("call filter rule %q uses unsupported system layer %q", item.ID, item.Layer)
	}
	if !supportedLanguage(item.Language) {
		return fmt.Errorf("call filter rule %q uses unsupported language %q", item.ID, item.Language)
	}
	if _, exists := seenIDs[item.ID]; exists {
		return fmt.Errorf("duplicate call filter rule ID %q", item.ID)
	}
	seenIDs[item.ID] = struct{}{}
	seenSymbols := make(map[string]struct{}, len(item.Symbols))
	for _, symbol := range item.Symbols {
		symbol = strings.TrimSpace(symbol)
		if symbol == "" {
			return fmt.Errorf("call filter rule %q has an empty symbol", item.ID)
		}
		if _, exists := seenSymbols[symbol]; exists {
			return fmt.Errorf("call filter rule %q repeats symbol %q", item.ID, symbol)
		}
		seenSymbols[symbol] = struct{}{}
	}
	return nil
}
func supportedLanguage(language string) bool {
	switch language {
	case basetypes.LanguageC, basetypes.LanguageCpp, basetypes.LanguageCSharp,
		basetypes.LanguageGo, basetypes.LanguageJava, basetypes.LanguageKotlin,
		basetypes.LanguagePHP, basetypes.LanguagePython, basetypes.LanguageRust,
		basetypes.LanguageTypeScript, basetypes.LanguageJavaScript,
		basetypes.LanguageRuby:
		return true
	default:
		return false
	}
}
