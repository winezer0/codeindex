// Package hygiene contains built-in code hygiene rules.
package hygiene

import (
	"fmt"

	"github.com/winezer0/codeindex/others/astquery/detector"
)

type Registry = detector.Registry
type ruleSpec = detector.RuleSpec

const CategoryHygiene = detector.CategoryHygiene

// Register adds all built-in hygiene rules to registry.
func Register(registry *detector.Registry) error {
	if registry == nil {
		return fmt.Errorf("rules/hygiene: nil registry")
	}
	registerHygieneJSConsoleLog(registry)
	registerHygieneJSDebugger(registry)
	registerHygienePyPrint(registry)
	registerHygienePyPdbSetTrace(registry)
	registerHygienePyBreakpoint(registry)
	registerHygieneRubyByebug(registry)
	registerHygieneFmtPrintln(registry)
	registerHygienePhpVarDump(registry)
	registerHygieneJavaStackTrace(registry)
	return nil
}

// registerSAST registers a hygiene rule specification in registry.
func registerSAST(registry *Registry, items ...ruleSpec) {
	for _, item := range items {
		registry.MustRegister(item.ToDetector())
	}
}
