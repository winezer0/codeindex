// Package review contains built-in correctness and code review rules.
package review

import (
	"fmt"

	"github.com/winezer0/codeindex/others/astquery/detector"
)

type Registry = detector.Registry
type ruleSpec = detector.RuleSpec

const CategoryReview = detector.CategoryReview

// Register adds all built-in review rules to registry.
func Register(registry *detector.Registry) error {
	if registry == nil {
		return fmt.Errorf("rules/review: nil registry")
	}
	registerGoReviewRules(registry)
	registerPyReviewRules(registry)
	return nil
}

// registerSAST registers a review rule specification in registry.
func registerSAST(registry *Registry, items ...ruleSpec) {
	for _, item := range items {
		registry.MustRegister(item.ToDetector())
	}
}
