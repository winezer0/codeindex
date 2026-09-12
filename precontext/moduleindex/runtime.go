package moduleindex

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/others/commentstrip"
	"github.com/winezer0/parser/basetypes"
)

// detectNPMRuntime derives npm runtime capabilities from explicit manifest and compiler evidence.
func detectNPMRuntime(root string, manifestData []byte) basetypes.RuntimeEnvironment {
	browser, node := false, false
	if len(manifestData) > 0 {
		browser, node = packageRuntimeEvidence(manifestData)
	}
	configPath := runtimeConfigPath(root)
	if evidence, ok := tsconfigRuntimeEvidenceFile(root, configPath, map[string]bool{}); ok {
		browser = browser || evidence.browser
		node = node || evidence.node
	}
	return runtimeFromEvidence(browser, node)
}

func packageRuntimeEvidence(data []byte) (bool, bool) {
	var value struct {
		Browser json.RawMessage `json:"browser"`
		Engines struct {
			Node string `json:"node"`
		} `json:"engines"`
	}
	if json.Unmarshal(data, &value) != nil {
		return false, false
	}
	return browserFieldEnabled(value.Browser), strings.TrimSpace(value.Engines.Node) != ""
}

func tsconfigRuntimeEvidence(data []byte) (bool, bool) {
	value, err := decodeTSConfig(data)
	if err != nil {
		return false, false
	}
	browser := value.CompilerOptions.Lib != nil && containsFold(*value.CompilerOptions.Lib, "dom")
	node := value.CompilerOptions.Types != nil && containsFold(*value.CompilerOptions.Types, "node")
	return browser, node
}

type tsconfigRuntimeConfig struct {
	Extends         stringList `json:"extends"`
	CompilerOptions struct {
		Lib   *[]string `json:"lib"`
		Types *[]string `json:"types"`
	} `json:"compilerOptions"`
}

type stringList []string

func (values *stringList) UnmarshalJSON(data []byte) error {
	var single string
	if err := json.Unmarshal(data, &single); err == nil {
		*values = []string{single}
		return nil
	}
	return json.Unmarshal(data, (*[]string)(values))
}

type runtimeEvidence struct {
	browser, node    bool
	libSet, typesSet bool
}

func decodeTSConfig(data []byte) (tsconfigRuntimeConfig, error) {
	var value tsconfigRuntimeConfig
	err := decodeJSONC(data, &value)
	return value, err
}

func tsconfigRuntimeEvidenceFile(root, configPath string, visiting map[string]bool) (runtimeEvidence, bool) {
	configPath = filepath.Clean(configPath)
	if configPath == "." || visiting[configPath] || !pathWithinRoot(root, configPath) {
		return runtimeEvidence{}, false
	}
	data, err := os.ReadFile(configPath)
	if err != nil {
		return runtimeEvidence{}, false
	}
	config, err := decodeTSConfig(data)
	if err != nil {
		return runtimeEvidence{}, false
	}
	visiting[configPath] = true
	defer delete(visiting, configPath)
	evidence := runtimeEvidence{}
	for _, extended := range config.Extends {
		parentPath := resolveExtendedTSConfig(root, configPath, extended)
		if parent, ok := tsconfigRuntimeEvidenceFile(root, parentPath, visiting); ok {
			evidence = mergeRuntimeEvidence(evidence, parent)
		}
	}
	if config.CompilerOptions.Lib != nil {
		evidence.browser = containsFold(*config.CompilerOptions.Lib, "dom")
		evidence.libSet = true
	}
	if config.CompilerOptions.Types != nil {
		evidence.node = containsFold(*config.CompilerOptions.Types, "node")
		evidence.typesSet = true
	}
	return evidence, true
}

func mergeRuntimeEvidence(current, next runtimeEvidence) runtimeEvidence {
	if next.libSet {
		current.browser, current.libSet = next.browser, true
	}
	if next.typesSet {
		current.node, current.typesSet = next.node, true
	}
	return current
}

func resolveExtendedTSConfig(root, configPath, extended string) string {
	extended = strings.TrimSpace(extended)
	if extended == "" {
		return ""
	}
	var candidate string
	if filepath.IsAbs(extended) {
		candidate = extended
	} else if strings.HasPrefix(extended, ".") {
		candidate = filepath.Join(filepath.Dir(configPath), filepath.FromSlash(extended))
	} else {
		candidate = resolveNodeModuleConfig(root, filepath.Dir(configPath), extended)
	}
	candidate = filepath.Clean(candidate)
	if !pathWithinRoot(root, candidate) {
		return ""
	}
	if strings.EqualFold(filepath.Ext(candidate), ".json") {
		return candidate
	}
	for _, option := range configCandidates(candidate) {
		if info, err := os.Stat(option); err == nil && !info.IsDir() {
			return option
		}
	}
	return candidate + ".json"
}

func resolveNodeModuleConfig(root, start, extended string) string {
	for directory := filepath.Clean(start); pathWithinRoot(root, directory); directory = filepath.Dir(directory) {
		candidate := filepath.Join(directory, "node_modules", filepath.FromSlash(extended))
		if resolved := firstExistingConfig(candidate); resolved != "" {
			return resolved
		}
		if directory == filepath.Clean(root) {
			break
		}
	}
	return filepath.Join(root, "node_modules", filepath.FromSlash(extended))
}

func configCandidates(candidate string) []string {
	return []string{candidate + ".json", filepath.Join(candidate, "tsconfig.json"), packageConfigEntry(candidate)}
}

func firstExistingConfig(candidate string) string {
	if strings.EqualFold(filepath.Ext(candidate), ".json") {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	for _, option := range configCandidates(candidate) {
		if option == "" {
			continue
		}
		if info, err := os.Stat(option); err == nil && !info.IsDir() {
			return option
		}
	}
	return ""
}

func packageConfigEntry(candidate string) string {
	data, err := os.ReadFile(filepath.Join(candidate, "package.json"))
	if err != nil {
		return ""
	}
	var manifest struct {
		TSConfig string `json:"tsconfig"`
	}
	if json.Unmarshal(data, &manifest) != nil || strings.TrimSpace(manifest.TSConfig) == "" {
		return ""
	}
	return filepath.Join(candidate, filepath.FromSlash(manifest.TSConfig))
}

func runtimeConfigPath(root string) string {
	for _, name := range []string{"tsconfig.json", "jsconfig.json"} {
		path := filepath.Join(root, name)
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path
		}
	}
	return filepath.Join(root, "tsconfig.json")
}

func pathWithinRoot(root, candidate string) bool {
	relative, err := filepath.Rel(filepath.Clean(root), filepath.Clean(candidate))
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

func browserFieldEnabled(raw json.RawMessage) bool {
	var value any
	if len(raw) == 0 || json.Unmarshal(raw, &value) != nil {
		return false
	}
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed) != ""
	case map[string]any:
		return len(typed) > 0
	default:
		return false
	}
}

func decodeJSONC(data []byte, target any) error {
	stripped, err := commentstrip.StripComments(string(data), "jsonc")
	if err != nil {
		return err
	}
	return json.Unmarshal(removeTrailingJSONCommas([]byte(stripped)), target)
}

func removeTrailingJSONCommas(data []byte) []byte {
	result := make([]byte, 0, len(data))
	inString := false
	escaped := false
	for index, current := range data {
		if inString {
			result = append(result, current)
			switch {
			case escaped:
				escaped = false
			case current == '\\':
				escaped = true
			case current == '"':
				inString = false
			}
			continue
		}
		if current == '"' {
			inString = true
			result = append(result, current)
			continue
		}
		if current == ',' && nextJSONToken(data[index+1:]) {
			continue
		}
		result = append(result, current)
	}
	return result
}

func nextJSONToken(data []byte) bool {
	for _, current := range data {
		if current == ' ' || current == '\t' || current == '\r' || current == '\n' {
			continue
		}
		return current == '}' || current == ']'
	}
	return false
}

func containsFold(values []string, target string) bool {
	for _, value := range values {
		if strings.EqualFold(strings.TrimSpace(value), target) {
			return true
		}
	}
	return false
}

func runtimeFromEvidence(browser, node bool) basetypes.RuntimeEnvironment {
	switch {
	case browser && node:
		return basetypes.RuntimeBrowserNode
	case browser:
		return basetypes.RuntimeBrowser
	case node:
		return basetypes.RuntimeNode
	default:
		return ""
	}
}
