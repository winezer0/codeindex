package engine

import (
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/ruleengine/rule"
)

func TestNewEngineConfig(t *testing.T) {
	config := NewEngineConfig()
	want := DefaultEngineConfig()
	if !reflect.DeepEqual(config, want) {
		t.Fatalf("NewEngineConfig() = %#v, want %#v", config, want)
	}
	if config.RegexFileWorkers <= 0 || config.RuleWorkers <= 0 {
		t.Fatalf("default worker counts = regex:%d rules:%d", config.RegexFileWorkers, config.RuleWorkers)
	}
	config.RegexFileWorkers = 2
	engine := New(Resources{}, &ruleSetEmpty, config)
	if got := engine.RegexFileWorkers(); got != 2 {
		t.Fatalf("RegexFileWorkers() = %d, want 2", got)
	}
	if budget := engine.TextSearchBudget(); budget.Workers != 2 || budget.MaxFileBytes <= 0 || budget.MaxTotalBytes <= 0 || budget.MaxFiles <= 0 || budget.MaxMatchesPerPattern <= 0 || budget.MaxPatternChecks <= 0 || budget.QueueSize <= 0 {
		t.Fatalf("TextSearchBudget() = %#v", budget)
	}
}

func TestEngineCapsConfiguredFlowDepth(t *testing.T) {
	config := NewEngineConfig()
	config.MaxCallFlowDepth = 501
	config.MaxTaintDepth = 1000
	engine := New(Resources{}, &ruleSetEmpty, config)
	if got := engine.CallFlowDepth(); got != 500 {
		t.Fatalf("CallFlowDepth() = %d, want 500", got)
	}
	if got := engine.TaintDepth(); got != 500 {
		t.Fatalf("TaintDepth() = %d, want 500", got)
	}
}

func TestEngineConfigRejectsInvalidWorkers(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*EngineConfig)
	}{
		{name: "regex workers", mutate: func(config *EngineConfig) { config.RegexFileWorkers = 0 }},
		{name: "rule workers", mutate: func(config *EngineConfig) { config.RuleWorkers = 0 }},
		{name: "file bytes", mutate: func(config *EngineConfig) { config.TextMaxFileBytes = 0 }},
		{name: "total bytes", mutate: func(config *EngineConfig) { config.TextMaxTotalBytes = 0 }},
		{name: "max files", mutate: func(config *EngineConfig) { config.TextMaxFiles = 0 }},
		{name: "matches", mutate: func(config *EngineConfig) { config.TextMaxMatchesPerPattern = 0 }},
		{name: "pattern checks", mutate: func(config *EngineConfig) { config.TextMaxPatternChecks = 0 }},
		{name: "queue", mutate: func(config *EngineConfig) { config.TextQueueSize = 0 }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			config := NewEngineConfig()
			test.mutate(&config)
			if err := New(Resources{}, &ruleSetEmpty, config).ValidateModes(); err == nil {
				t.Fatal("ValidateModes() error = nil")
			}
		})
	}
}

var ruleSetEmpty = rule.RuleSet{}
