package callresolution

import (
	"sort"

	"github.com/winezer0/parser/basetypes"
)

// ValueTypeFact describes scope evidence for one value-flow type candidate.
type ValueTypeFact struct {
	Node           *basetypes.Node
	SameFile       bool
	Reachable      bool
	SameRepository bool
}

// ResolveValueType applies file, reachable-directory, repository, and unique fallback precedence.
func ResolveValueType(facts []ValueTypeFact) *basetypes.Node {
	valid := make([]ValueTypeFact, 0, len(facts))
	for _, fact := range facts {
		if fact.Node != nil && (fact.Node.Kind == basetypes.KindType || fact.Node.Kind == basetypes.KindInterface) {
			valid = append(valid, fact)
		}
	}
	sort.SliceStable(valid, func(i, j int) bool { return valid[i].Node.ID < valid[j].Node.ID })
	for _, tier := range []func(ValueTypeFact) bool{
		func(fact ValueTypeFact) bool { return fact.SameFile },
		func(fact ValueTypeFact) bool { return fact.Reachable },
		func(fact ValueTypeFact) bool { return fact.SameRepository },
	} {
		matched := valueTypeMatches(valid, tier)
		if len(matched) == 1 {
			return matched[0]
		}
	}
	if len(valid) == 1 {
		return valid[0].Node
	}
	return nil
}

// valueTypeMatches returns nodes matching one scope tier.
func valueTypeMatches(facts []ValueTypeFact, match func(ValueTypeFact) bool) []*basetypes.Node {
	result := make([]*basetypes.Node, 0, len(facts))
	for _, fact := range facts {
		if match(fact) {
			result = append(result, fact.Node)
		}
	}
	return result
}
