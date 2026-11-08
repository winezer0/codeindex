// Package entrypoint resolves Rule external-source selectors using persisted public catalogs.
package entrypoint

import (
	"net/http"
	"strings"

	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/graphrelations"
)

const (
	separator    = "::"
	pathPrefix   = "/"
	configPrefix = "cfg::"
	viperPrefix  = "viper::"
	flagsPrefix  = "flags::"
	mapPrefix    = "k8s_cm::"
	secretPrefix = "k8s_secret::"
	tagPrefix    = "struct_tag::"
)

// IsSelector reports a contract/configuration selector rather than an ordinary symbol name.
func IsSelector(name string) bool {
	return isHTTPMethod(name) || strings.HasPrefix(name, pathPrefix) || strings.Contains(name, separator)
}

// CompileCatalogRequest uses native structural kinds and canonical route normalization.
// The caller bounds Limit; Resolve supplies portable defaults before compiling.
func CompileCatalogRequest(request Request) toolscontract.NodeCatalogRequest {
	text := request.Selector
	kinds := []basetypes.NodeKind{basetypes.KindContract}
	switch {
	case isHTTPMethod(text):
		text = basetypes.ContractHTTP + separator + text + separator
	case strings.HasPrefix(text, pathPrefix):
		text, _ = graphrelations.NormalizeRoutePath(text)
	case isConfigSelector(text):
		text = configKey(text)
		kinds = []basetypes.NodeKind{basetypes.KindConfigKey, basetypes.KindContract}
		if strings.HasPrefix(request.Selector, configPrefix) {
			kinds = []basetypes.NodeKind{basetypes.KindConfigKey}
		}
	}
	return toolscontract.NodeCatalogRequest{CatalogScope: request.Scope, CatalogPage: toolscontract.CatalogPage{Limit: request.Limit}, Text: text, Kinds: kinds}
}

// MatchesSelector validates external identity after the catalog's diagnostic text filtering.
func MatchesSelector(node toolscontract.NodeInfo, selector string) bool {
	if node.Kind == basetypes.KindConfigKey {
		if strings.HasPrefix(selector, configPrefix) {
			return node.ID == selector
		}
		parts := strings.SplitN(selector, separator, 2)
		return isConfigSelector(selector) && len(parts) == 2 && strings.EqualFold(node.Ecosys, parts[0]) && node.Name == configKey(selector)
	}
	if node.Kind != basetypes.KindContract {
		return false
	}
	name := node.Name
	if name == "" {
		name = node.QualName
	}
	if isHTTPMethod(selector) {
		return strings.HasPrefix(name, basetypes.ContractHTTP+separator+selector+separator)
	}
	if strings.HasPrefix(selector, pathPrefix) {
		canonical, _ := graphrelations.NormalizeRoutePath(selector)
		return strings.HasPrefix(name, basetypes.ContractHTTP+separator) && (strings.HasSuffix(name, separator+canonical) || strings.HasSuffix(name, separator+selector))
	}
	return name == selector || strings.HasPrefix(name, selector+separator)
}

// RelationKinds preserves external-source ownership without inferring a call edge.
func RelationKinds(node toolscontract.NodeInfo) []basetypes.EdgeKind {
	if node.Kind == basetypes.KindConfigKey {
		return []basetypes.EdgeKind{basetypes.EdgeReadsConfig, basetypes.EdgeReadsEnv, basetypes.EdgeUsesEnv}
	}
	for _, protocol := range []string{basetypes.ContractHTTP, basetypes.ContractGRPC, basetypes.ContractGraphQL, basetypes.ContractWS} {
		if strings.HasPrefix(node.Name, protocol+separator) {
			return []basetypes.EdgeKind{basetypes.EdgeProvides}
		}
	}
	return []basetypes.EdgeKind{basetypes.EdgeConsumes, basetypes.EdgeProvides}
}

// isConfigSelector recognizes the persisted parser configuration namespaces.
func isConfigSelector(selector string) bool {
	for _, prefix := range []string{configPrefix, basetypes.ContractEnv + separator, viperPrefix, flagsPrefix, mapPrefix, secretPrefix, tagPrefix} {
		if strings.HasPrefix(selector, prefix) {
			return true
		}
	}
	return false
}

// configKey extracts the persisted key while preserving its internal namespace separators.
func configKey(selector string) string {
	if strings.HasPrefix(selector, configPrefix) {
		parts := strings.SplitN(selector, separator, 3)
		if len(parts) == 3 {
			return parts[2]
		}
	}
	if index := strings.Index(selector, separator); index >= 0 {
		return selector[index+len(separator):]
	}
	return selector
}

// isHTTPMethod recognizes the standard execution-source method selectors.
func isHTTPMethod(name string) bool {
	switch name {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch, http.MethodHead, http.MethodOptions, http.MethodConnect, http.MethodTrace:
		return true
	default:
		return false
	}
}
