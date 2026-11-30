package rule

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestRuleValidateTestCases(t *testing.T) {
	base := Rule{ConfirmationKind: "data",
		Name: "embedded-test", Description: "test",
		Severity: SeverityHigh, Category: CategoryCommandInjection,
		Mode: ModeCF, Locate: LocateNode, Languages: []string{"go"}, Sinks: []string{"sink"},
	}
	tests := []struct {
		name      string
		cases     []RuleTestCase
		wantError string
	}{
		{name: "valid inherited language", cases: []RuleTestCase{{Name: "match", Expect: TestExpectMatch, Files: []RuleTestFile{{Path: "main.go", Content: "package main"}}}}},
		{name: "invalid expectation", cases: []RuleTestCase{{Name: "match", Expect: "yes", Files: []RuleTestFile{{Path: "main.go"}}}}, wantError: "unsupported expectation"},
		{name: "escaping path", cases: []RuleTestCase{{Name: "match", Expect: TestExpectMatch, Files: []RuleTestFile{{Path: "../main.go"}}}}, wantError: "escapes the fixture root"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			current := base
			current.TestCases = test.cases
			err := current.Validate()
			if test.wantError == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorContains(t, err, test.wantError)
		})
	}
}

func TestRuleTestCasesRoundTripYAMLAndJSON(t *testing.T) {
	document := RuleFile{Rules: []Rule{{ConfirmationKind: "data",
		Name: "embedded-test", Description: "test", Severity: SeverityHigh, Category: CategoryCommandInjection,
		Mode: ModeCF, Locate: LocateNode, Languages: []string{"go"}, Sinks: []string{"sink"},
		TestCases: []RuleTestCase{{Name: "match", Expect: TestExpectMatch, Files: []RuleTestFile{{Path: "main.go", Content: "package main\n"}}}},
	}}}
	tests := []struct {
		name      string
		marshal   func(any) ([]byte, error)
		unmarshal func([]byte, any) error
	}{
		{name: "yaml", marshal: yaml.Marshal, unmarshal: yaml.Unmarshal},
		{name: "json", marshal: json.Marshal, unmarshal: json.Unmarshal},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			encoded, err := test.marshal(document)
			require.NoError(t, err)
			var decoded RuleFile
			require.NoError(t, test.unmarshal(encoded, &decoded))
			require.Equal(t, document, decoded)
		})
	}
}
