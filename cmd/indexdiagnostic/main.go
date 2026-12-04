package main

import (
	"context"
	"fmt"
	"os"
	"strconv"

	"github.com/winezer0/codeindex/indexprep"
)

const (
	diagnosticHeapProcess           = "diagnostic"
	diagnosticNoSemanticEnvironment = "CODEINDEX_DIAGNOSTIC_NO_SEMANTIC"
	diagnosticDefaultMode           = "semantic_default"
	diagnosticNoSemanticMode        = "no_semantic"
	diagnosticModeError             = "invalid diagnostic no-semantic setting"
	diagnosticFailureExitCode       = 2
)

type diagnosticAnalysisConfig struct {
	Mode                string
	EnableSemanticPhase bool
	EnableGoAnalysis    bool
	EnableLSP           bool
	EnableSCIP          bool
}

// main dispatches worker protocol before running the parent diagnostic lifecycle.
func main() {
	if handled, err := runProfiledDiagnosticWorker(os.Args[1:], os.Stdin, os.Stdout); handled {
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(diagnosticFailureExitCode)
		}
		return
	}
	if err := runDiagnostic(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(diagnosticFailureExitCode)
	}
}

// diagnosticRequest keeps native defaults unless the isolated no-semantic mode is selected.
func diagnosticRequest(root, setting string) (indexprep.Request, diagnosticAnalysisConfig, error) {
	request := indexprep.DefaultRequest(root)
	disabled := false
	if setting != "" {
		var err error
		disabled, err = strconv.ParseBool(setting)
		if err != nil {
			return indexprep.Request{}, diagnosticAnalysisConfig{}, fmt.Errorf("%s: %w", diagnosticModeError, err)
		}
	}
	mode := diagnosticDefaultMode
	if disabled {
		mode = diagnosticNoSemanticMode
		request.IndexConfig.EnableSemanticPhase = false
		request.IndexConfig.EnableGoAnalysis = false
		request.IndexConfig.EnableLSP = false
		request.IndexConfig.EnableSCIP = false
	}
	config := request.IndexConfig
	return request, diagnosticAnalysisConfig{Mode: mode, EnableSemanticPhase: config.EnableSemanticPhase, EnableGoAnalysis: config.EnableGoAnalysis, EnableLSP: config.EnableLSP, EnableSCIP: config.EnableSCIP}, nil
}
