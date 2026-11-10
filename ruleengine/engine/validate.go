package engine

import (
	"fmt"
	"os"
	"strings"

	"github.com/winezer0/codeindex/ruleengine/rule"
)

// ValidateModes validates the Engine configuration required to run the specified rule modes.
func (e *Engine) ValidateModes(modes ...rule.RuleMode) error {
	if e == nil {
		return fmt.Errorf(engineRequiredMessage)
	}
	if e.rules == nil {
		return fmt.Errorf(rulesRequiredMessage)
	}
	if e.config.MaxCallFlowDepth <= 0 || e.config.MaxTaintDepth <= 0 || e.config.ContextLines < 0 ||
		e.config.RegexFileWorkers <= 0 || e.config.RuleWorkers <= 0 || e.config.TextMaxFileBytes <= 0 ||
		e.config.TextMaxTotalBytes <= 0 || e.config.TextMaxFiles <= 0 || e.config.TextMaxMatchesPerPattern <= 0 || e.config.TextMaxPatternChecks <= 0 || e.config.TextQueueSize <= 0 {
		return fmt.Errorf(invalidOptionsMessage)
	}
	if !e.config.PathRetention.Valid() {
		return fmt.Errorf(invalidRetentionMessage, e.config.PathRetention)
	}
	budget := e.config.FlowBudget
	if budget.MaxDepth < 0 || budget.MaxNodes < 0 || budget.MaxEdges < 0 || budget.MaxPaths < 0 ||
		budget.MaxStates < 0 || budget.MaxFanout < 0 || budget.MaxCandidates < 0 {
		return fmt.Errorf(invalidOptionsMessage)
	}
	expansion := e.config.ExpansionBudget
	if expansion.MaxCandidates < 0 || expansion.MaxTraversalDepth < 0 || expansion.MaxTraversalNodes < 0 ||
		expansion.MaxTraversalEdges < 0 || expansion.MaxFunctionFanout < 0 || expansion.MaxValueFlowEdges < 0 ||
		expansion.MaxFunctionComplexity < 0 || expansion.MaxLoopDepth < 0 {
		return fmt.Errorf(invalidOptionsMessage)
	}
	if err := validateUniqueRuleNames(e.rules); err != nil {
		return err
	}
	if len(modes) == 0 {
		return nil
	}
	for _, mode := range modes {
		if err := e.validateMode(mode); err != nil {
			return err
		}
	}
	return nil
}

// validateUniqueRuleNames rejects ambiguous rule identities.
func validateUniqueRuleNames(rules *rule.RuleSet) error {
	seen := make(map[string]struct{}, len(rules.Rules))
	for index := range rules.Rules {
		name := strings.TrimSpace(rules.Rules[index].Name)
		if name == "" {
			continue
		}
		if _, exists := seen[name]; exists {
			return fmt.Errorf(duplicateRuleMessage, name)
		}
		seen[name] = struct{}{}
	}
	return nil
}

func (e *Engine) validateMode(mode rule.RuleMode) error {
	switch mode {
	case rule.ModeCF, rule.ModeTF:
		return e.requireProvider(mode)
	case rule.ModeNone:
		return e.requireSourceRoot(mode)
	default:
		return fmt.Errorf(unsupportedModeMessage, mode)
	}
}

func (e *Engine) requireProvider(mode rule.RuleMode) error {
	if e.resources.Session == nil {
		return fmt.Errorf(sessionRequiredMessage, mode)
	}
	return nil
}

// validateRules validates all rules selected for this execution before dispatch.
func (e *Engine) validateRules(modes []rule.RuleMode) error {
	if len(modes) == 0 {
		return nil
	}
	for index := range e.rules.Rules {
		current := &e.rules.Rules[index]
		if !containsMode(modes, current.GetMode()) {
			continue
		}
		if err := current.Validate(); err != nil {
			return fmt.Errorf(invalidRuleMessage, current.Name, err)
		}
	}
	return nil
}

func (e *Engine) requireSourceRoot(mode rule.RuleMode) error {
	if strings.TrimSpace(e.config.SourceRoot) == "" {
		return fmt.Errorf(sourceRootRequiredMessage, mode)
	}
	info, err := os.Stat(e.config.SourceRoot)
	if err != nil {
		return fmt.Errorf(sourceRootErrorMessage, mode, err)
	}
	if !info.IsDir() {
		return fmt.Errorf(sourceRootDirectoryMessage, mode)
	}
	return nil
}

func (e *Engine) ruleModes() []rule.RuleMode {
	if e == nil || e.rules == nil {
		return nil
	}
	modes := make([]rule.RuleMode, 0, len(e.rules.Rules))
	for index := range e.rules.Rules {
		modes = append(modes, e.rules.Rules[index].GetMode())
	}
	return modes
}
