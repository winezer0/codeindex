// Package catalogcandidate discovers and ranks unresolved callable catalog entries.
package catalogcandidate

import (
	"sort"

	"github.com/winezer0/codeindex/resolver/argumentcompat"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/callshape"
	"github.com/winezer0/parser/langmeta/externalapi"
	"github.com/winezer0/parser/langmeta/stdlib"
)

// RankedFunction is a function catalog entry with its structural rank.
type RankedFunction struct {
	Function stdlib.Function
	Rank     int
}

// Method is a normalized standard-library or dependency method entry.
type Method struct {
	Language     string
	PackagePath  string
	ReceiverType string
	Name         string
	ArgCount     *basetypes.ArityRange
	ParamTypes   []string
	ModuleClass  basetypes.ModuleClass
	Origin       string
}

// Plan describes a bounded catalog candidate materialization decision.
type Plan[T any] struct {
	Candidates []T
	Total      int
	Limit      int
	Truncated  bool
}

// PlanCandidates discards an over-limit set before graph materialization begins.
func PlanCandidates[T any](candidates []T, limit int) Plan[T] {
	plan := Plan[T]{Total: len(candidates), Limit: limit}
	if limit > 0 && len(candidates) > limit {
		plan.Truncated = true
		return plan
	}
	plan.Candidates = append([]T(nil), candidates...)
	return plan
}

// Materialize executes a bounded plan and never invokes the adapter for truncated input.
func Materialize[T, R any](plan Plan[T], materialize func(T) (R, error)) ([]R, error) {
	if plan.Truncated || materialize == nil {
		return nil, nil
	}
	result := make([]R, 0, len(plan.Candidates))
	for _, candidate := range plan.Candidates {
		value, err := materialize(candidate)
		if err != nil {
			return nil, err
		}
		result = append(result, value)
	}
	return result, nil
}

// RankFunctions filters incompatible arities and orders stronger call-shape matches first.
func RankFunctions(callArity *basetypes.ArityRange, candidates []stdlib.FunctionCandidate) []RankedFunction {
	result := make([]RankedFunction, 0, len(candidates))
	for _, candidate := range candidates {
		function, ok := stdlib.MatchFunction(candidate.Function, callshape.Call{Arity: callArity})
		if !ok {
			continue
		}
		rank := 10
		if function.ArgCount != nil && callArity != nil {
			rank += 20
			if function.ArgCount.IsExact() && callArity.IsExact() && function.ArgCount.String() == callArity.String() {
				rank += 10
			}
		}
		result = append(result, RankedFunction{Function: function, Rank: rank})
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].Rank != result[j].Rank {
			return result[i].Rank > result[j].Rank
		}
		return result[i].Function.PackagePath < result[j].Function.PackagePath
	})
	return result
}

// FindMethods returns de-duplicated catalog methods compatible with call facts.
func FindMethods(language, methodName, importPath string, callArity *basetypes.ArityRange, argumentTypes []string) []Method {
	if language == "" || methodName == "" {
		return nil
	}
	result := make([]Method, 0)
	seen := make(map[string]struct{})
	add := func(method Method) {
		if method.PackagePath == "" || method.ReceiverType == "" || method.Name == "" || !arityCompatible(method.ArgCount, callArity) {
			return
		}
		fixed := method.ArgCount == nil || method.ArgCount.Max != nil
		if fixed && argumentcompat.EvaluateLanguage(language, method.ParamTypes, argumentTypes) == basetypes.EvidenceConflict || (importPath != "" && method.PackagePath != importPath) {
			return
		}
		key := method.Language + "\x00" + method.PackagePath + "\x00" + method.ReceiverType + "\x00" + method.Name + "\x00" + arityKey(method.ArgCount)
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		method.ParamTypes = append([]string(nil), method.ParamTypes...)
		result = append(result, method)
	}
	for _, candidate := range stdlib.FindReceiverMethodCandidatesByName(language, methodName) {
		method, ok := stdlib.MatchMethod(candidate.Method, callshape.Call{Arity: callArity, ArgumentTypes: argumentTypes})
		if !ok {
			continue
		}
		add(Method{Language: method.Language, PackagePath: method.PackagePath, ReceiverType: method.ReceiverType, Name: method.Name, ArgCount: method.ArgCount, ParamTypes: method.ParamTypes, ModuleClass: basetypes.ModuleStandardLibrary, Origin: basetypes.OriginASTInferred})
	}
	for _, candidate := range externalapi.FindReceiverMethodCandidatesByName(language, methodName) {
		method := candidate.Method
		add(Method{Language: method.Language, PackagePath: method.PackagePath, ReceiverType: method.ReceiverType, Name: method.Name, ArgCount: method.ArgCount, ParamTypes: method.ParamTypes, ModuleClass: basetypes.ModuleDependency, Origin: basetypes.OriginASTInferred})
	}
	return result
}

// arityCompatible reports whether catalog and call arities may describe the same call.
func arityCompatible(expected, actual *basetypes.ArityRange) bool {
	return expected == nil || actual == nil || expected.Intersects(*actual)
}

// arityKey returns a stable optional arity identity.
func arityKey(value *basetypes.ArityRange) string {
	if value == nil {
		return ""
	}
	return value.String()
}
