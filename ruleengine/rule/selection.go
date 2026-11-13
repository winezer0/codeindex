package rule

import "fmt"

const (
	noSelectedRules          = "no executable rules selected"
	unknownSelectedRule      = "unknown or disabled rule ID %q"
	duplicateSelectionSource = "duplicate rule ID %q in execution snapshot"
)

// SelectIDs detaches selected definitions and provenance, treating nil as all and empty as none.
func (input *RuleSet) SelectIDs(ids []string) (*RuleSet, error) {
	if ids == nil {
		return input.Clone(), nil
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf(noSelectedRules)
	}
	byID := make(map[string]Rule)
	if input != nil {
		for _, current := range input.Rules {
			if _, exists := byID[current.ID]; exists {
				return nil, fmt.Errorf(duplicateSelectionSource, current.ID)
			}
			byID[current.ID] = current
		}
	}
	selected := &RuleSet{Sources: make(map[string]RuleSource)}
	seen := make(map[string]bool)
	for _, id := range ids {
		current, exists := byID[id]
		if !exists || id == "" {
			return nil, fmt.Errorf(unknownSelectedRule, id)
		}
		if seen[id] {
			continue
		}
		selected.Rules = append(selected.Rules, current)
		selected.Sources[id] = input.Sources[id]
		seen[id] = true
	}
	return selected.Clone(), nil
}
