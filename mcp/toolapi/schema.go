package toolapi

func objectSchema(properties map[string]any, required []string) map[string]any {
	if properties == nil {
		properties = map[string]any{}
	}
	out := map[string]any{"type": "object", "properties": properties}
	if len(required) > 0 {
		out["required"] = required
	}
	return out
}
func callQuerySchema() map[string]any {
	return objectSchema(withScopeFilter(map[string]any{
		"symbol":                     stringSchema("Target symbol query."),
		"depth":                      integerSchema("Maximum call graph traversal depth."),
		"limit":                      integerSchema("Maximum number of results."),
		"scan_budget":                integerSchema("Maximum number of scanned edges."),
		"confidence":                 confidenceSchema(),
		"include_dynamic_candidates": booleanSchema("Include query-time dynamic candidate branches."),
	}), []string{"symbol"})
}
func withScopeFilter(properties map[string]any) map[string]any {
	if properties == nil {
		properties = map[string]any{}
	}
	for key, value := range scopeFilterProperties() {
		properties[key] = value
	}
	return properties
}
func scopeFilterProperties() map[string]any {
	return map[string]any{
		"workspace_id": stringSchema("Optional workspace identity filter."),
		"repo_prefix":  stringSchema("Optional canonical repository prefix filter."),
		"project_id":   stringSchema("Optional repository-relative project identity; root is '.'."),
		"scope_id":     stringSchema("Optional complete code-scope identity filter."),
		"package":      stringSchema("Optional exact package/module name filter."),
		"language":     stringSchema("Optional programming language filter."),
	}
}
func stringSchema(description string) map[string]any {
	return map[string]any{"type": "string", "description": description}
}
func integerSchema(description string) map[string]any {
	return map[string]any{"type": "integer", "description": description}
}
func booleanSchema(description string) map[string]any {
	return map[string]any{"type": "boolean", "description": description}
}
func stringArraySchema(description string) map[string]any {
	return map[string]any{
		"type":        "array",
		"description": description,
		"items":       map[string]any{"type": "string"},
	}
}

func confidenceSchema() map[string]any {
	return objectSchema(map[string]any{
		"origins": stringArraySchema("Optional evidence origin filters."),
		"states":  stringArraySchema("Optional resolution state filters."),
	}, nil)
}
