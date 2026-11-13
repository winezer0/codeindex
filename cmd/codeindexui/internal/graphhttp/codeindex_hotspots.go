package graphhttp

import (
	"github.com/winezer0/codeindex/tools/toolscontract"
)

const hotspotUnavailableMessage = "hotspot capability unavailable"

// hotspotResponse adds HTTP availability and display diagnostics to native query evidence.
type hotspotResponse struct {
	toolscontract.RiskHotspotsResult
	Available  bool                          `json:"available"`
	Reason     string                        `json:"reason,omitempty"`
	Truncation toolscontract.QueryTruncation `json:"truncation"`
}

// projectHotspots preserves native fields and the WebUI's existing availability envelope.
func projectHotspots(result toolscontract.RiskHotspotsResult) hotspotResponse {
	result.Hotspots = append([]toolscontract.RiskHotspot{}, result.Hotspots...)
	response := hotspotResponse{RiskHotspotsResult: result, Available: true,
		Truncation: toolscontract.QueryTruncation{Truncated: result.Truncated, ScannedEdges: result.ScannedEdges}}
	if result.TruncationReason != "" {
		response.Truncation.Reasons = []string{result.TruncationReason}
	}
	return response
}
