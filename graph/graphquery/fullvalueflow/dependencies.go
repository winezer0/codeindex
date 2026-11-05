package fullvalueflow

import (
	"context"
	"sort"
)

// collectDependencies follows native callable evidence under the original request-wide edge budget.
func (c *candidateCollector) collectDependencies(ctx context.Context, maxDepth int) error {
	for depth := 1; depth < maxDepth && !c.truncated; depth++ {
		frontier := c.dependencyFrontier()
		if len(frontier) == 0 {
			return nil
		}
		if err := c.collectFrontier(ctx, frontier); err != nil {
			return err
		}
	}
	if c.truncated {
		return nil
	}
	c.depthBoundary = true
	return c.collectFrontier(ctx, c.dependencyFrontier())
}

// dependencyFrontier orders unvisited accepted owners for deterministic bounded expansion.
func (c *candidateCollector) dependencyFrontier() []string {
	var frontier []string
	for id := range c.scored {
		if !c.visited[id] {
			frontier = append(frontier, id)
		}
	}
	sort.Strings(frontier)
	return frontier
}

// collectFrontier visits every selected native owner at most once, including recursive call cycles.
func (c *candidateCollector) collectFrontier(ctx context.Context, frontier []string) error {
	for _, id := range frontier {
		if c.truncated {
			return nil
		}
		c.visited[id] = true
		if err := c.collectEndpoint(ctx, id, c.scored[id].candidate.Node); err != nil {
			return err
		}
	}
	return nil
}
