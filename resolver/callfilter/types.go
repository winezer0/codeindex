package callfilter

import "github.com/winezer0/parser/basetypes"

// Match describes the rule that matched a low-value call.
type Match struct {
	RuleID string
	Reason string
}

// Stats aggregates low-value call filtering results.
type Stats struct {
	FilteredCallsTotal        int
	FilteredRelatedEdgesTotal int
	CleanupSkipped            int
	FilteredCallsByRule       map[string]int
}

// Merge adds another filtering result to the receiver.
func (s *Stats) Merge(other Stats) {
	if s == nil {
		return
	}
	s.FilteredCallsTotal += other.FilteredCallsTotal
	s.FilteredRelatedEdgesTotal += other.FilteredRelatedEdgesTotal
	s.CleanupSkipped += other.CleanupSkipped
	if len(other.FilteredCallsByRule) == 0 {
		return
	}
	if s.FilteredCallsByRule == nil {
		s.FilteredCallsByRule = make(map[string]int)
	}
	for ruleID, count := range other.FilteredCallsByRule {
		s.FilteredCallsByRule[ruleID] += count
	}
}

// Clone returns an independent copy of the filtering statistics.
func (s Stats) Clone() Stats {
	copy := s
	if s.FilteredCallsByRule != nil {
		copy.FilteredCallsByRule = make(map[string]int, len(s.FilteredCallsByRule))
		for ruleID, count := range s.FilteredCallsByRule {
			copy.FilteredCallsByRule[ruleID] = count
		}
	}
	return copy
}

// Filter contains an immutable exact-match index of embedded call rules.
type Filter struct {
	index map[string]map[basetypes.SystemLayer]map[string]map[string]Match
}

// TargetTuple identifies the normalized target fields used for matching.
type TargetTuple struct {
	Language string
	Layer    basetypes.SystemLayer
	Package  string
	Symbol   string
}

// CallHint supplies target fields when an unresolved edge lacks parser context.
type CallHint struct {
	Language string
	Layer    basetypes.SystemLayer
	Package  string
	Symbol   string
}

// NewFilter constructs a filter from a validated exact-match index.
func NewFilter(index map[string]map[basetypes.SystemLayer]map[string]map[string]Match) *Filter {
	return &Filter{index: index}
}

// ParseTarget returns the structured target carried by an edge.
func ParseTarget(edge *basetypes.Edge) (basetypes.ToNode, bool) {
	if edge == nil {
		return basetypes.ToNode{}, false
	}
	target := basetypes.ParseUnifiedNodeID(edge.To)
	if target.FilePath != "" {
		return basetypes.ToNode{}, false
	}
	return target, true
}
