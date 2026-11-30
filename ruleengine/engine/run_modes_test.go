package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/ruleengine/rule"
)

func TestRunRuleModes(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(
		filepath.Join(root, "main.go"),
		[]byte("package main\nvar password = \"secret\"\n"),
		0o600,
	); err != nil {
		t.Fatalf("write source: %v", err)
	}
	rules := &rule.RuleSet{Rules: []rule.Rule{
		{Description: "Fixture audit guidance", Locate: "CODE", ConfirmationKind: "data",
			Name:     "invalid",
			Severity: rule.SeverityHigh,
			Category: rule.CategorySensitiveDataLeak,
			Mode:     rule.ModeNone,
			Sinks:    []string{"["},
		},
		{Description: "Fixture audit guidance", Locate: "CODE", ConfirmationKind: "data",
			Name:     "password",
			Severity: rule.SeverityHigh,
			Category: rule.CategorySensitiveDataLeak,
			Mode:     rule.ModeNone,
			Sinks:    []string{"password"},
		},
	}}
	config := NewEngineConfig()
	config.SourceRoot = root
	scanner := New(Resources{}, rules, config)

	findings, err := scanner.RunRuleModes(context.Background(), RuleRunOptions{
		Modes:           []rule.RuleMode{rule.ModeNone},
		ContinueOnError: true,
	})
	if err == nil {
		t.Fatal("RunRuleModes() error = nil")
	}
	if findings != nil {
		t.Fatalf("RunRuleModes() findings = %#v", findings)
	}
}

func TestRunRuleModesFailFast(t *testing.T) {
	config := NewEngineConfig()
	config.SourceRoot = t.TempDir()
	scanner := New(Resources{}, &rule.RuleSet{Rules: []rule.Rule{{Description: "Fixture audit guidance", Locate: "CODE", ConfirmationKind: "data",
		Name:     "invalid",
		Severity: rule.SeverityHigh,
		Category: rule.CategorySensitiveDataLeak,
		Mode:     rule.ModeNone,
		Sinks:    []string{"["},
	}}}, config)

	findings, err := scanner.RunByRuleTypesWithContext(context.Background(), rule.ModeNone)
	if err == nil {
		t.Fatal("RunByRuleTypesWithContext() error = nil")
	}
	if findings != nil {
		t.Fatalf("RunByRuleTypesWithContext() findings = %#v", findings)
	}
}

func TestRunRuleModesRequiresEngine(t *testing.T) {
	var scanner *Engine
	if _, err := scanner.RunRuleModes(context.Background(), RuleRunOptions{}); err == nil {
		t.Fatal("RunRuleModes() error = nil")
	}
}

func TestRunEntryValidation(t *testing.T) {
	tests := []struct {
		name string
		run  func() error
	}{
		{
			name: "run requires rules",
			run: func() error {
				_, err := New(Resources{}, nil).Run()
				return err
			},
		},
		{
			name: "run by type requires rules",
			run: func() error {
				_, err := New(Resources{}, nil).RunByRuleTypes(rule.ModeNone)
				return err
			},
		},
		{
			name: "run requires context",
			run: func() error {
				_, err := New(Resources{}, &rule.RuleSet{}).RunWithContext(nil)
				return err
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := test.run(); err == nil {
				t.Fatal("run error = nil")
			}
		})
	}
}

func TestRunWithContextCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := New(Resources{}, &rule.RuleSet{}).RunWithContext(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("RunWithContext() error = %v", err)
	}
}
