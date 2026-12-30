package analysiscontract

import (
	"encoding/json"
	"fmt"
	"maps"
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// SystemEnvironmentSnapshot binds explicit target evidence to the existing analysis snapshot.
func SystemEnvironmentSnapshot(snapshot string, environments map[string]basetypes.SystemEnvironment) (string, error) {
	if !validSystemEnvironments(environments) {
		return "", fmt.Errorf("invalid system environment evidence")
	}
	var metadata ContractMetadata
	if err := json.Unmarshal([]byte(snapshot), &metadata); err != nil {
		return "", err
	}
	metadata.SystemEnvironments = canonicalSystemEnvironments(environments)
	data, err := json.Marshal(metadata)
	return string(data), err
}

// SystemEnvironmentContractMatches rejects incremental reuse after target evidence changes.
func SystemEnvironmentContractMatches(snapshot string, environments map[string]basetypes.SystemEnvironment) bool {
	var metadata ContractMetadata
	if json.Unmarshal([]byte(snapshot), &metadata) != nil {
		return false
	}
	if !validSystemEnvironments(metadata.SystemEnvironments) || !validSystemEnvironments(environments) {
		return false
	}
	return maps.Equal(canonicalSystemEnvironments(metadata.SystemEnvironments), canonicalSystemEnvironments(environments))
}

// validSystemEnvironments rejects malformed evidence even when static catalog revisions still match.
func validSystemEnvironments(environments map[string]basetypes.SystemEnvironment) bool {
	for language, environment := range environments {
		if language == "" || language != strings.TrimSpace(language) || environment.Validate() != nil {
			return false
		}
	}
	return true
}

// canonicalSystemEnvironments omits empty evidence while preserving every declared language boundary.
func canonicalSystemEnvironments(environments map[string]basetypes.SystemEnvironment) map[string]basetypes.SystemEnvironment {
	var result map[string]basetypes.SystemEnvironment
	for language, environment := range environments {
		if environment == (basetypes.SystemEnvironment{}) {
			continue
		}
		if result == nil {
			result = make(map[string]basetypes.SystemEnvironment)
		}
		result[language] = environment
	}
	return result
}
