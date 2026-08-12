// Package rules aggregates the built-in rule categories.
package rules

import (
	"fmt"

	"github.com/winezer0/codeindex/others/astquery/detector"
	"github.com/winezer0/codeindex/others/astquery/rules/hygiene"
	"github.com/winezer0/codeindex/others/astquery/rules/review"
	"github.com/winezer0/codeindex/others/astquery/rules/sast"
)

// UnsafePatternDetectors lists rules exposed by unsafe-pattern analysis.
var UnsafePatternDetectors = append([]string(nil), sast.UnsafePatternDetectors...)

// RegisterAll explicitly registers every built-in rule category.
func RegisterAll(registry *detector.Registry) error {
	if registry == nil {
		return fmt.Errorf("rules: nil registry")
	}
	if err := sast.Register(registry); err != nil {
		return err
	}
	if err := hygiene.Register(registry); err != nil {
		return err
	}
	return review.Register(registry)
}
