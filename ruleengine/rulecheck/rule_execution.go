package rulecheck

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/ruleengine"
	"github.com/winezer0/codeindex/ruleengine/codematch"
	"github.com/winezer0/codeindex/ruleengine/finding"
	"github.com/winezer0/codeindex/ruleengine/rule"
	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

const (
	fixtureContextRequired  = "context is required"
	fixtureRuleRequired     = "rule is required"
	fixtureWorkspacePattern = "codeindex-rule-test-*"
	fixtureProjectDirectory = "project"
	fixtureMemoryDatabase   = ":memory:"
	fixtureRouteMapOff      = "off"
	fixtureDefaultDepth     = 24
	fixturePathLimit        = 100
)

// ExecuteFixture runs isolated caller-owned files through the public native Rule engine.
// It returns partial candidates together with any incomplete execution or cleanup error.
func ExecuteFixture(ctx context.Context, current *rule.Rule, files []SampleFile) (count int, err error) {
	if ctx == nil {
		return 0, errors.New(fixtureContextRequired)
	}
	if current == nil {
		return 0, errors.New(fixtureRuleRequired)
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if err := current.Validate(); err != nil {
		return 0, err
	}
	files, err = validateSampleFiles(files)
	if err != nil {
		return 0, err
	}
	workspace, err := os.MkdirTemp("", fixtureWorkspacePattern)
	if err != nil {
		return 0, fmt.Errorf("create temporary rule fixture: %w", err)
	}
	defer func() { err = errors.Join(err, os.RemoveAll(workspace)) }()
	root := filepath.Join(workspace, fixtureProjectDirectory)
	if err := writeSampleFiles(root, files); err != nil {
		return 0, err
	}
	if current.GetLocate() == rule.LocateCode && current.GetMode() == rule.ModeNone {
		return executeNativeFixture(ctx, current, root, nil)
	}
	store, err := graph_sqlite.Open(fixtureMemoryDatabase)
	if err != nil {
		return 0, fmt.Errorf("create fixture graph: %w", err)
	}
	config := indexer.DefaultConfig()
	config.MaxWorkers = 1
	config.CrashIsolation = false
	config.EnableLSP = false
	config.EnableGoAnalysis = true
	config.EnableSCIP = false
	config.EnableTSTypes = false
	config.RouteMapMode = fixtureRouteMapOff
	index, err := indexer.New(store, indexer.NewRegistry(), config, nil)
	if err != nil {
		return 0, errors.Join(fmt.Errorf("create fixture indexer: %w", err), store.Close())
	}
	if _, err := index.IndexCtx(ctx, root); err != nil {
		return 0, errors.Join(fmt.Errorf("index rule fixture: %w", err), index.Close(), store.Close())
	}
	if err := index.Close(); err != nil {
		return 0, errors.Join(fmt.Errorf("close fixture index: %w", err), store.Close())
	}
	queries, err := codequery.NewSession(codequery.SessionConfig{Root: root, Source: store, Closer: store})
	if err != nil {
		return 0, errors.Join(err, store.Close())
	}
	defer func() { err = errors.Join(err, queries.Close()) }()
	return executeNativeFixture(ctx, current, root, queries)
}

// executeNativeFixture shares the same text, graph and candidate projection as standalone callers.
func executeNativeFixture(ctx context.Context, current *rule.Rule, root string, queries *codequery.Session) (int, error) {
	depth := current.MaxDepth
	if depth <= 0 {
		depth = fixtureDefaultDepth
	}
	result := ruleengine.Scan(ctx, ruleengine.Request{
		Session: queries, Code: codematch.Request{Root: root, Rules: []*rule.Rule{current}},
		Options: toolscontract.FlowQueryOptions{MaxDepth: depth, Limit: fixturePathLimit},
	})
	item := result.Rules[0]
	if item.Incomplete && (item.Node != nil || item.Code != nil) {
		return len(item.Findings), &finding.RuleExecutionError{Node: item.Node, Code: item.Code, Cause: item.Error}
	}
	return len(item.Findings), item.Error
}

// writeSampleFiles materializes previously validated relative fixture paths.
func writeSampleFiles(root string, files []SampleFile) error {
	if err := os.MkdirAll(root, 0o700); err != nil {
		return fmt.Errorf("create fixture project: %w", err)
	}
	for _, file := range files {
		target := filepath.Join(root, filepath.FromSlash(file.Path))
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return fmt.Errorf("create fixture directory for %q: %w", file.Path, err)
		}
		if err := os.WriteFile(target, file.Code, 0o600); err != nil {
			return fmt.Errorf("write fixture file %q: %w", file.Path, err)
		}
	}
	return nil
}
