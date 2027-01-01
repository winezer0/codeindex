package callresolution

import "github.com/winezer0/parser/basetypes"

// CandidateIdentityConflict rejects proven language and relation-kind contradictions.
// Missing identities remain unknown; this check never confirms a call target.
func CandidateIdentityConflict(edge *basetypes.Edge, caller, candidate *basetypes.Node) (basetypes.CandidateExclusion, bool) {
	if edge == nil || candidate == nil || (edge.Kind != basetypes.EdgeCalls && edge.Kind != basetypes.EdgeInstantiates && edge.Kind != basetypes.EdgeSpawns) {
		return basetypes.CandidateExclusion{}, false
	}
	language := candidateCallerLanguage(edge, caller)
	conflict := basetypes.CandidateExclusion{CandidateID: candidate.ID, Evidence: basetypes.EvidenceTypeInference}
	if edge.CallBoundaryKind == basetypes.CallBoundaryCode && language != "" && candidate.Language != "" && callableLanguageFamily(language) != callableLanguageFamily(candidate.Language) {
		conflict.Reason = basetypes.CandidateExclusionLanguageConflict
		return conflict, true
	}
	if language == basetypes.LanguageGo && edge.Kind == basetypes.EdgeInstantiates {
		switch candidate.Kind {
		case basetypes.KindFunction, basetypes.KindMethod, basetypes.KindClosure:
			conflict.Reason = basetypes.CandidateExclusionRelationKindConflict
			return conflict, true
		}
	}
	return basetypes.CandidateExclusion{}, false
}

// candidateCallerLanguage reads source facts before target hints without decoding an ID.
func candidateCallerLanguage(edge *basetypes.Edge, caller *basetypes.Node) string {
	if caller != nil && caller.Language != "" {
		return caller.Language
	}
	if source, ok := edge.UnresolvedSourceInfo(); ok && source.Language != "" {
		return source.Language
	}
	return edge.TargetIdentity().Language
}

// callableLanguageFamily preserves native source interoperability without inventing FFI edges.
func callableLanguageFamily(language string) string {
	switch language {
	case basetypes.LanguageJavaScript, basetypes.LanguageTypeScript:
		return basetypes.LanguageJavaScript
	case basetypes.LanguageC, basetypes.LanguageCpp:
		return basetypes.LanguageC
	case basetypes.LanguageJava, basetypes.LanguageKotlin:
		return basetypes.LanguageJava
	default:
		return language
	}
}
