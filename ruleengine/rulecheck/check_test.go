package rulecheck

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/parser/languages/golang"
)

func TestValidateSampleMatchesParsedNodeRule(t *testing.T) {
	current := &rule.Rule{ConfirmationKind: "data",
		Name: "go-command-injection", Description: "test node matching",
		Severity: rule.SeverityHigh, Category: rule.CategoryCommandInjection,
		Mode: rule.ModeTF, Locate: rule.LocateNode, Languages: []string{"go"},
		Sources: []string{`^os\.Getenv$`}, Sinks: []string{`^os/exec\.Command$`},
	}
	sample := Sample{
		Language: "go",
		Files: []SampleFile{{Path: "main.go", Code: []byte(`package main

import (
	"os"
	"os/exec"
)

func main() {
	input := os.Getenv("CMD")
	_ = exec.Command(input)
}

`)}},
	}

	result, err := ValidateSample(context.Background(), current, sample, golang.NewGoExtractor())
	require.NoError(t, err)
	require.True(t, result.Passed, "validation result: %+v", result)
	require.Empty(t, result.Missing)
	require.Len(t, result.Matches, 2)
	t.Logf("rule sample check: %+v", result)
}

func TestValidateSampleReportsSyntaxErrors(t *testing.T) {
	current := &rule.Rule{ConfirmationKind: "data",
		Name: "go-command-injection", Description: "test node matching",
		Severity: rule.SeverityHigh, Category: rule.CategoryCommandInjection,
		Mode: rule.ModeTF, Locate: rule.LocateNode, Languages: []string{"go"},
		Sources: []string{`Getenv`}, Sinks: []string{`Command`},
	}
	result, err := ValidateSample(context.Background(), current, Sample{
		Language: "go", Files: []SampleFile{{Path: "main.go", Code: []byte("package main\nfunc main() {")}},
	}, golang.NewGoExtractor())
	require.NoError(t, err)
	require.False(t, result.Passed)
	require.NotEmpty(t, result.ParseError)
	t.Logf("rule sample check: %+v", result)
}

func TestValidateSampleMatchesCodeRule(t *testing.T) {
	current := &rule.Rule{ConfirmationKind: "data",
		Name: "config-secret", Description: "test text matching",
		Severity: rule.SeverityHigh, Category: rule.CategorySensitiveDataLeak,
		Mode: rule.ModeNone, Locate: rule.LocateCode, Suffixes: []string{".env"},
		Sinks: []string{`(?i)access_key`},
	}
	result, err := ValidateSample(context.Background(), current, Sample{
		Language: "text", Files: []SampleFile{{Path: "config.env", Code: []byte("access_key=example")}},
	}, nil)
	require.NoError(t, err)
	require.True(t, result.Passed, "validation result: %+v", result)
	require.Equal(t, 1, result.Matches[0].Line)
	t.Logf("rule sample check: %+v", result)
}

// TestValidateSampleCodeSuffixUnion verifies the production file-selection contract.
func TestValidateSampleCodeSuffixUnion(t *testing.T) {
	current := &rule.Rule{ConfirmationKind: "data",
		Name: "config-secret", Description: "test text matching",
		Severity: rule.SeverityHigh, Category: rule.CategorySensitiveDataLeak,
		Mode: rule.ModeNone, Locate: rule.LocateCode,
		Languages: []string{"go"}, Suffixes: []string{".env.production"},
		Sinks: []string{"access_key"},
	}
	result, err := ValidateSample(context.Background(), current, Sample{
		Language: "text", Files: []SampleFile{{Path: "config.ENV.PRODUCTION", Code: []byte("access_key=fake")}},
	}, nil)
	require.NoError(t, err)
	require.True(t, result.Passed)
}

func TestValidateSampleIndexesMultipleGoFilesWithoutGoMod(t *testing.T) {
	current := &rule.Rule{ConfirmationKind: "data",
		Name: "go-command-injection", Description: "test cross-file node matching",
		Severity: rule.SeverityHigh, Category: rule.CategoryCommandInjection,
		Mode: rule.ModeTF, Locate: rule.LocateNode, Languages: []string{"go"},
		Sources: []string{`^getInput$`}, Sinks: []string{`^runCommand$`},
	}
	sample := Sample{
		Language: "go",
		Files: []SampleFile{
			{Path: "input.go", Code: []byte(`package main
func getInput() string { return "sample" }
`)},
			{Path: "command.go", Code: []byte(`package main
func runCommand(value string) {}
`)},
		},
	}

	result, err := ValidateSample(context.Background(), current, sample, golang.NewGoExtractor())
	require.NoError(t, err)
	require.True(t, result.Passed, "validation result: %+v", result)
	require.Len(t, result.Matches, 2)
	require.ElementsMatch(t, []string{"input.go", "command.go"}, []string{result.Matches[0].File, result.Matches[1].File})
}

func TestValidateSampleTreatsPatternsAsAlternativesWithinRole(t *testing.T) {
	current := &rule.Rule{ConfirmationKind: "data",
		Name: "config-secret", Description: "test alternatives",
		Severity: rule.SeverityHigh, Category: rule.CategorySensitiveDataLeak,
		Mode: rule.ModeNone, Locate: rule.LocateCode, Suffixes: []string{".env"},
		Sinks: []string{`missing_key`, `access_key`},
	}
	result, err := ValidateSample(context.Background(), current, Sample{
		Language: "text", Files: []SampleFile{{Path: "config.env", Code: []byte("access_key=fake")}},
	}, nil)
	require.NoError(t, err)
	require.True(t, result.Passed)
	require.Equal(t, []string{"sink: missing_key"}, result.Missing)
}
