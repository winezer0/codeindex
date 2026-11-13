// Package catalog combines immutable defaults and caller-owned user rules.
package catalog

import (
	"crypto/rand"
	"errors"
	"log/slog"
	"sync"

	"github.com/winezer0/codeindex/ruleengine/builtin"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/ruleengine/scanconfig"
)

const policyRevisionConflict = "rule policy revision conflict"

// Catalog owns user file access and the effective rule selection policy.
type Catalog struct {
	files    *rule.FileCatalog
	policyMu sync.RWMutex
	policy   scanconfig.Policy
}

// New composes a directory with the default bundle without opening graph resources.
func New(config scanconfig.RuleConfig) *Catalog {
	return NewWithLogger(config, slog.Default())
}

// NewWithLogger composes a catalog that reports invalid user files through logger.
func NewWithLogger(config scanconfig.RuleConfig, logger *slog.Logger) *Catalog {
	return &Catalog{files: rule.NewFileCatalogWithLogger(config.UserDir, logger), policy: scanconfig.Policy{
		BuiltinEnabled: config.BuiltinsEnabled(), DisabledIDs: append([]string{}, config.DisabledIDs...), Revision: rand.Text(),
	}}
}

// effective composes definitions and applies user replacements by ID.
func (c *Catalog) effective(management bool) ([]rule.CatalogEntry, error) {
	policy, err := c.Policy()
	if err != nil {
		return nil, err
	}
	users, err := c.files.List()
	if err != nil {
		return nil, err
	}
	var defaults []rule.CatalogEntry
	if management || policy.BuiltinEnabled {
		defaults, err = builtin.List()
		if err != nil {
			return nil, err
		}
	}
	if !management {
		return rule.MergeCatalogs(defaults, users, policy.BuiltinEnabled, policy.DisabledIDs)
	}
	entries, err := rule.MergeCatalogs(defaults, users, true, nil)
	byID := map[string]bool{}
	disabled := map[string]bool{}
	for _, entry := range defaults {
		byID[entry.Rule.ID] = true
	}
	for _, id := range policy.DisabledIDs {
		disabled[id] = true
	}
	for i := range entries {
		entry := &entries[i]
		entry.Overridden = entry.Origin == rule.OriginUser && byID[entry.Rule.ID]
		entry.Disabled = disabled[entry.Rule.ID] || (entry.Origin == rule.OriginBuiltin && !policy.BuiltinEnabled)
	}
	return entries, err
}

// List includes disabled definitions for management without enabling their execution.
func (c *Catalog) List() ([]rule.CatalogEntry, error) { return c.effective(true) }

// Load returns a detached effective rule set for an execution snapshot.
func (c *Catalog) Load() (*rule.RuleSet, error) {
	entries, err := c.effective(false)
	if err != nil {
		return nil, err
	}
	result := &rule.RuleSet{Rules: make([]rule.Rule, 0, len(entries)), Sources: make(map[string]rule.RuleSource, len(entries))}
	for _, entry := range entries {
		result.Rules = append(result.Rules, entry.Rule)
		result.Sources[entry.Rule.ID] = rule.RuleSource{Origin: entry.Origin, Revision: entry.Revision, BuiltinRevision: entry.BuiltinRevision}
	}
	return result.Clone(), nil
}

// Save writes only user definitions; an existing builtin ID creates a replacement.
func (c *Catalog) Save(current rule.Rule, revision string) (rule.CatalogEntry, error) {
	users, err := c.files.List()
	if err != nil {
		return rule.CatalogEntry{}, err
	}
	found := false
	for _, entry := range users {
		if entry.Rule.ID == current.ID {
			found = true
		}
	}
	baseline := ""
	defaults, err := builtin.List()
	if err != nil {
		return rule.CatalogEntry{}, err
	}
	for _, entry := range defaults {
		if entry.Rule.ID == current.ID {
			baseline = entry.Revision
			if !found && revision == entry.Revision {
				revision = ""
			}
			break
		}
	}
	return c.files.SaveWithBuiltinRevision(current, revision, baseline)
}

// Delete removes only a user definition and permits the builtin to reappear.
func (c *Catalog) Delete(id, revision string) error { return c.files.Delete(id, revision) }

// Policy returns a detached snapshot of this application's in-memory source policy.
func (c *Catalog) Policy() (scanconfig.Policy, error) {
	c.policyMu.RLock()
	defer c.policyMu.RUnlock()
	current := c.policy
	current.DisabledIDs = append([]string{}, current.DisabledIDs...)
	return current, nil
}

// UpdatePolicy changes future rule loads without modifying application configuration files.
func (c *Catalog) UpdatePolicy(input scanconfig.Policy) (scanconfig.Policy, error) {
	c.policyMu.Lock()
	defer c.policyMu.Unlock()
	current := c.policy
	current.DisabledIDs = append([]string{}, current.DisabledIDs...)
	if input.Revision != current.Revision {
		return current, errors.New(policyRevisionConflict)
	}
	input.DisabledIDs = append([]string{}, input.DisabledIDs...)
	input.Revision = rand.Text()
	c.policy = input
	input.DisabledIDs = append([]string{}, input.DisabledIDs...)
	return input, nil
}
