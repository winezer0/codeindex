// Package candidaterank ranks candidates using structural call-site evidence.
package candidaterank

import (
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// CallFacts contains the call-site facts used for ranking.
type CallFacts struct {
	Language     string
	ImportPath   string
	ReceiverType string
	ArgCount     *basetypes.ArityRange
}

// Structural orders a candidate without changing graph confidence.
func Structural(call CallFacts, candidate *basetypes.Node) int {
	if candidate == nil {
		return 0
	}
	rank := 0
	if call.Language != "" && candidate.Language == call.Language {
		rank += 10
	}
	if call.ImportPath != "" && candidate.PkgName == strings.TrimSpace(call.ImportPath) {
		rank += 100
	}
	if receiver := simpleTypeName(call.ReceiverType); receiver != "" && receiver == simpleTypeName(candidate.TypeName) {
		rank += 80
	}
	if call.ArgCount != nil && candidate.ArgCount != nil && candidate.ArgCount.Intersects(*call.ArgCount) {
		rank += 20
	}
	return rank
}

// simpleTypeName removes common package and pointer qualification.
func simpleTypeName(name string) string {
	name = strings.TrimLeft(strings.TrimSpace(name), "*&")
	if index := strings.LastIndexAny(name, ".:/"); index >= 0 {
		return name[index+1:]
	}
	return name
}
