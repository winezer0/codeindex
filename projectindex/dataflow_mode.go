package projectindex

import "fmt"

// DataflowMode selects which value-flow extraction stages are published with an index.
type DataflowMode string

const (
	DataflowModeOff   DataflowMode = "off"
	DataflowModeBasic DataflowMode = "basic"
	DataflowModeFull  DataflowMode = "full"
)

// ResolveDataflowMode applies the legacy full-value-flow flag when no explicit mode is supplied.
func ResolveDataflowMode(mode DataflowMode, legacyFullValueFlowEnabled bool) (DataflowMode, error) {
	if mode == "" {
		if legacyFullValueFlowEnabled {
			return DataflowModeFull, nil
		}
		return DataflowModeBasic, nil
	}
	if mode != DataflowModeOff && mode != DataflowModeBasic && mode != DataflowModeFull {
		return "", fmt.Errorf("graphindex: unsupported dataflow mode %q", mode)
	}
	if legacyFullValueFlowEnabled && mode != DataflowModeFull {
		return "", fmt.Errorf("graphindex: legacy full_value_flow_enabled conflicts with dataflow_mode %q", mode)
	}
	return mode, nil
}

// DataflowModeForCapabilities projects a published build into its effective mode.
func DataflowModeForCapabilities(baseValueFlowEnabled, fullValueFlowEnabled bool) DataflowMode {
	if fullValueFlowEnabled {
		return DataflowModeFull
	}
	if baseValueFlowEnabled {
		return DataflowModeBasic
	}
	return DataflowModeOff
}
