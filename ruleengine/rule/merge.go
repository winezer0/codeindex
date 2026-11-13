package rule

import (
	"fmt"
	"sort"
)

const duplicateSourceID = "duplicate rule ID %q in %s catalog"

// MergeCatalogs resolves complete definitions by ID, with user entries taking precedence.
// Disabled IDs are removed after replacement so disabling never restores a builtin.
func MergeCatalogs(builtin, user []CatalogEntry, builtinEnabled bool, disabledIDs []string) ([]CatalogEntry, error) {
	resolved := make(map[string]CatalogEntry)
	if builtinEnabled {
		if err := mergeSource(resolved, builtin, OriginBuiltin); err != nil {
			return nil, err
		}
	}
	if err := mergeSource(resolved, user, OriginUser); err != nil {
		return nil, err
	}
	for _, id := range disabledIDs {
		delete(resolved, id)
	}
	result := make([]CatalogEntry, 0, len(resolved))
	for _, entry := range resolved {
		result = append(result, entry)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Rule.ID < result[j].Rule.ID })
	return result, nil
}

// mergeSource validates a source independently before admitting its definitions.
func mergeSource(resolved map[string]CatalogEntry, entries []CatalogEntry, origin string) error {
	seen := make(map[string]struct{}, len(entries))
	for _, entry := range entries {
		if err := validCatalogID(entry.Rule.ID); err != nil {
			return err
		}
		if _, exists := seen[entry.Rule.ID]; exists {
			return fmt.Errorf(duplicateSourceID, entry.Rule.ID, origin)
		}
		if err := entry.Rule.Validate(); err != nil {
			return err
		}
		seen[entry.Rule.ID] = struct{}{}
		entry.Origin = origin
		if previous, ok := resolved[entry.Rule.ID]; ok && previous.Origin == OriginBuiltin {
			entry.BuiltinRevision = previous.Revision
			entry.BuiltinChanged = entry.BaseRevision != "" && entry.BaseRevision != previous.Revision
			entry.Overridden = true
		}
		resolved[entry.Rule.ID] = entry
	}
	return nil
}
