// Package routeprefix provides route prefix handling.
package prefix

import (
	"path/filepath"
	"regexp"
	"strings"

	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
)

// normalizePrefix ensures the route prefix starts with '/'.
func normalizePrefix(prefix string) string {
	prefix = strings.TrimSuffix(prefix, "/")
	if prefix == "" {
		return ""
	}
	if !strings.HasPrefix(prefix, "/") {
		return "/" + prefix
	}
	return prefix
}

// JoinPrefix joins the route prefix with the path.
func JoinPrefix(prefix, path string) string {
	prefix = strings.TrimSuffix(prefix, "/")
	path = strings.TrimPrefix(path, "/")
	if prefix == "" {
		return "/" + path
	}
	return prefix + "/" + path
}

// ApplyPrefix applies the route prefix to all contracts (using canonical paths).
func ApplyPrefix(contracts []contractmodel.Contract, prefix string) []contractmodel.Contract {
	if prefix == "" {
		return contracts
	}
	for i := range contracts {
		if oldPath, ok := contracts[i].Meta[basetypes.MetaPath].(string); ok {
			newPath := JoinPrefix(prefix, oldPath)
			contracts[i].Meta[basetypes.MetaPath] = newPath
			if method, ok := contracts[i].Meta[basetypes.MetaMethod].(string); ok {
				cid, _, _ := contractmodel.MakeHTTPContractID(method, newPath)
				contracts[i].ID = cid
			}
		}
	}
	return contracts
}

// DetectCommonPrefix detects the common prefix from a list of file paths.
func DetectCommonPrefix(paths []string) string {
	if len(paths) == 0 {
		return ""
	}
	prefix := filepath.ToSlash(filepath.Dir(paths[0]))
	for _, p := range paths[1:] {
		dir := filepath.ToSlash(filepath.Dir(p))
		for !strings.HasPrefix(dir, prefix) && prefix != "" {
			prefix = filepath.ToSlash(filepath.Dir(prefix))
		}
	}
	return prefix
}

// ResolveRelativePath resolves a relative path.
func ResolveRelativePath(basePath, relPath string) string {
	baseDir := filepath.Dir(basePath)
	return filepath.ToSlash(filepath.Join(baseDir, relPath))
}

// JoinRouterPrefixes analyzes router prefix declarations in source files and updates contract path metadata.
func JoinRouterPrefixes(reg *contractmodel.Registry, scanFiles []string, srcFor func(filePath string) []byte) {
	if reg == nil || srcFor == nil {
		return
	}
	detectors := DefaultDetectors()
	for _, filePath := range scanFiles {
		src := srcFor(filePath)
		if len(src) == 0 {
			continue
		}
		prefixes := detectForFile(detectors, filePath, src)
		if len(prefixes) == 0 {
			continue
		}
		applyPrefixesToFile(reg, filePath, src, prefixes)
	}
}

// applyPrefixesToFile applies detected prefixes to all contracts in the specified file.
// applyPrefixesToFile applies only prefixes associated with each route receiver.
func applyPrefixesToFile(reg *contractmodel.Registry, filePath string, src []byte, prefixes []RouterPrefix) {
	contracts := reg.ByFile(filePath)
	if len(contracts) == 0 {
		return
	}
	for i := range contracts {
		matched := scopedPrefixesForContract(src, contracts[i], prefixes)
		applyPrefixesToContract(reg, contracts[i], matched)
	}
}

// scopedPrefixesForContract filters file prefixes by the route receiver symbol.
func scopedPrefixesForContract(src []byte, contract contractmodel.Contract, prefixes []RouterPrefix) []RouterPrefix {
	if routerContextResolved(contract) {
		return nil
	}
	receiver := routeReceiverAtLine(src, contract.Line)
	if receiver != "" {
		var matched []RouterPrefix
		for _, prefix := range prefixes {
			if prefix.Name == receiver && !prefix.IsMount {
				matched = append(matched, prefix)
			}
		}
		return matched
	}
	if len(prefixes) == 1 && !prefixes[0].IsMount {
		return prefixes
	}
	return nil
}

// routerContextResolved reports whether parser facts already carry router scope information.
func routerContextResolved(contract contractmodel.Contract) bool {
	if contract.Meta == nil {
		return false
	}
	symbol, _ := contract.Meta[basetypes.MetaRouterSymbol].(string)
	scope, _ := contract.Meta[basetypes.MetaRouterScopeID].(string)
	return symbol != "" || scope != ""
}

// routeReceiverAtLine extracts the router receiver at a contract source line.
func routeReceiverAtLine(src []byte, line int) string {
	lines := strings.Split(string(src), "\n")
	if line <= 0 || line > len(lines) {
		return ""
	}
	text := strings.TrimSpace(lines[line-1])
	patterns := []*regexp.Regexp{
		regexp.MustCompile(`@([A-Za-z_]\w*)\.`),
		regexp.MustCompile(`\b([A-Za-z_]\w*)\.(?:get|post|put|delete|patch|options|head|route)\s*\(`),
	}
	for _, pattern := range patterns {
		if match := pattern.FindStringSubmatch(text); len(match) == 2 {
			return match[1]
		}
	}
	return ""
}

// applyPrefixesToContract applies all prefixes to a single contract sequentially and writes back to the registry.
func applyPrefixesToContract(reg *contractmodel.Registry, c contractmodel.Contract, prefixes []RouterPrefix) {
	originalID := c.ID
	path := ""
	if p, ok := c.Meta[basetypes.MetaPath].(string); ok {
		path = p
	}
	if path == "" {
		return
	}
	for _, prefix := range prefixes {
		path = JoinPrefix(normalizePrefix(prefix.Prefix), path)
	}
	if path == c.Meta[basetypes.MetaPath] {
		return
	}
	c.Meta = cloneMeta(c.Meta)
	c.Meta[basetypes.MetaPath] = path
	if method, ok := c.Meta[basetypes.MetaMethod].(string); ok {
		c.ID = contractmodel.MakeContractID(c.Type, method+" "+path, method, "", path)
	}
	reg.ReplaceByID(originalID, []contractmodel.Contract{c})
}

// cloneMeta deep-copies the Meta map.
func cloneMeta(meta map[string]any) map[string]any {
	if meta == nil {
		return nil
	}
	out := make(map[string]any, len(meta))
	for k, v := range meta {
		out[k] = v
	}
	return out
}

// Ensure basetypes is referenced
var _ = basetypes.KindContract
