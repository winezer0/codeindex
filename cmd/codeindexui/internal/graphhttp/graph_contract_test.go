package graphhttp

import (
	"os"
	"reflect"
	"regexp"
	"testing"

	"github.com/winezer0/parser/basetypes"
)

func TestFrontendGraphContractMatchesGo(t *testing.T) {
	content, err := os.ReadFile("../../frontend/src/graph_contract.ts")
	if err != nil {
		t.Fatal(err)
	}
	assertTypeScriptValues(t, string(content), "ResolutionStates", resolutionStateStrings(basetypes.QueryResolutionStates()))
	assertTypeScriptValues(t, string(content), "EdgeOrigins", basetypes.KnownOrigins())
}

func assertTypeScriptValues(t *testing.T, content, name string, want []string) {
	t.Helper()
	block := regexp.MustCompile(`(?s)export const ` + name + ` = \{(.*?)\} as const`).FindStringSubmatch(content)
	if len(block) != 2 {
		t.Fatalf("TypeScript contract %s was not found", name)
	}
	matches := regexp.MustCompile(`:\s*["']([^"']+)["']`).FindAllStringSubmatch(block[1], -1)
	got := make([]string, 0, len(matches))
	for _, match := range matches {
		got = append(got, match[1])
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("TypeScript %s = %#v, Go contract = %#v", name, got, want)
	}
}

func resolutionStateStrings(states []basetypes.QueryResolutionState) []string {
	result := make([]string, len(states))
	for index, state := range states {
		result[index] = string(state)
	}
	return result
}
