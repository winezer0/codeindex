package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/winezer0/codeindex/ruleengine/rule"
)

func TestValidateModes(t *testing.T) {
	tests := []struct {
		name      string
		engine    *Engine
		modes     []rule.RuleMode
		wantError string
	}{
		{
			name:      "requires engine",
			modes:     []rule.RuleMode{rule.ModeNone},
			wantError: "engine is required",
		},
		{
			name:      "requires rules",
			engine:    New(Resources{}, nil),
			modes:     []rule.RuleMode{rule.ModeNone},
			wantError: "rules are required",
		},
		{
			name:      "regex requires source root",
			engine:    New(Resources{}, &rule.RuleSet{}),
			modes:     []rule.RuleMode{rule.ModeNone},
			wantError: "source root is required",
		},
		{
			name:      "path mode requires provider",
			engine:    New(Resources{}, &rule.RuleSet{}),
			modes:     []rule.RuleMode{rule.ModeCF},
			wantError: "shared query session is required",
		},
		{
			name:      "composite checks source root first",
			engine:    New(Resources{}, &rule.RuleSet{}),
			modes:     []rule.RuleMode{rule.ModeNone},
			wantError: "source root is required",
		},
		{
			name:      "rejects unknown mode",
			engine:    New(Resources{}, &rule.RuleSet{}),
			modes:     []rule.RuleMode{"UNKNOWN"},
			wantError: "unsupported rule mode",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := test.engine.ValidateModes(test.modes...)
			if err == nil || !strings.Contains(err.Error(), test.wantError) {
				t.Fatalf("ValidateModes() error = %v, want %q", err, test.wantError)
			}
		})
	}
}

func TestValidateModesSuccess(t *testing.T) {
	config := NewEngineConfig()
	config.SourceRoot = t.TempDir()
	owner, _ := executionEngine(t)
	scanner := New(Resources{Session: owner.Session()}, &rule.RuleSet{}, config)
	for _, modes := range [][]rule.RuleMode{
		{rule.ModeCF},
		{rule.ModeTF},
		{rule.ModeCF},
		{rule.ModeNone, rule.ModeNone},
		{rule.ModeNone},
	} {
		if err := scanner.ValidateModes(modes...); err != nil {
			t.Fatalf("ValidateModes(%v) error = %v", modes, err)
		}
	}
}

// TestValidateModesRejectsNonDirectoryRoot verifies source roots before execution.
func TestValidateModesRejectsNonDirectoryRoot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "main.go")
	if err := os.WriteFile(path, []byte("package main\n"), 0o600); err != nil {
		t.Fatalf("write source: %v", err)
	}
	config := NewEngineConfig()
	config.SourceRoot = path
	scanner := New(Resources{}, &rule.RuleSet{}, config)
	err := scanner.ValidateModes(rule.ModeNone)
	if err == nil || !strings.Contains(err.Error(), "not a directory") {
		t.Fatalf("ValidateModes() error = %v", err)
	}
}
