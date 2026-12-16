package analysiscontract

import "github.com/winezer0/parser/basetypes"

// Semantic category values shared by graph producers and consumers.
const (
	SemanticCategoryRequestBinding = "request_binding"
	SemanticCategoryQueryGet       = "query_get"
	SemanticCategoryFormValue      = "form_value"
	SemanticCategoryPathValue      = "path_value"
	SemanticCategoryHeaderValue    = "header_value"
	SemanticCategoryBodyValue      = "body_value"
	SemanticCategoryCookieValue    = "cookie_value"
)

// IsRequestBindingCategory reports whether a semantic category identifies request-derived input.
func IsRequestBindingCategory(category string) bool {
	switch category {
	case SemanticCategoryQueryGet, SemanticCategoryFormValue, SemanticCategoryPathValue,
		SemanticCategoryHeaderValue, SemanticCategoryBodyValue, SemanticCategoryCookieValue,
		SemanticCategoryRequestBinding:
		return true
	default:
		return false
	}
}

// IsRequestSourceReturn recognizes an owned request origin with a return slot and call identity.
func IsRequestSourceReturn(edge *basetypes.Edge) bool {
	if edge == nil {
		return false
	}
	fact := basetypes.DataflowFactFromEdge(edge)
	return IsRequestBindingCategory(fact.SemanticCategory) && fact.CallerCallable != "" && fact.HasReturnIndex &&
		(fact.CallSiteID != "" || (fact.SourceFile != "" && fact.Line > 0))
}
