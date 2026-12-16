package main

import (
	"testing"

	"github.com/winezer0/parser/pipeline"
)

func TestParserExtractOptions(t *testing.T) {
	tests := []struct {
		name             string
		disableValueFlow bool
		wantEnabled      bool
	}{
		{name: "default keeps value flow disabled", wantEnabled: false},
		{name: "performance mode disables value flow", disableValueFlow: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			options := parserExtractOptions(cliArgs{disableValueFlow: tt.disableValueFlow})
			if got := options.StageEnabled(pipeline.StageFullValueFlow); got != tt.wantEnabled {
				t.Fatalf("value flow enabled = %t, want %t", got, tt.wantEnabled)
			}
		})
	}
}
func TestParseFlagsFullValueFlow(t *testing.T) {
	args, err := parseFlags([]string{"--repo", ".", "--enable-full-value-flow"})
	if err != nil {
		t.Fatal(err)
	}
	if !parserExtractOptions(args).StageEnabled(pipeline.StageFullValueFlow) {
		t.Fatal("full value flow must be enabled by the index flag")
	}
}

func TestParseFlagsPerformanceMode(t *testing.T) {
	args, err := parseFlags([]string{"--repo", ".", "--disable-value-flow"})
	if err != nil {
		t.Fatal(err)
	}
	if !args.disableValueFlow {
		t.Fatal("disable value flow flag should enable performance mode")
	}
}
