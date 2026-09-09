package indexer

import (
	"runtime"

	"github.com/winezer0/codeindex/indexer/buildidentity"
	"github.com/winezer0/codeindex/pkg/excludes"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
)

// TransformRule defines an external command transform rule that processes file byte content before it enters the parser.
type TransformRule struct {
	// Name is the human-readable name of the rule, used only for logging.
	Name string
	// Glob is the glob pattern to match file paths (e.g. "**/*.proto").
	Glob string
	// Command is the external command to run (first element is the command name, rest are arguments).
	// The command reads file content from stdin and writes transformed content to stdout.
	Command []string
	// Language, if non-empty, reclassifies files matching this rule as the specified language.
	Language string
	// TimeoutSeconds limits command runtime; 0 means use the default timeout (30 seconds).
	TimeoutSeconds int
}

// IndexConfig is the configuration struct for the new indexer package (slim version).
// Compared to the reference version, it trims clones, npm alias, workspace membership, and other config items.
type IndexConfig struct {
	// MaxWorkers controls both Phase 1 file scheduling and crash-isolated parser workers; 0 uses logical CPU count.
	MaxWorkers int
	// MaxFileSize is the maximum byte size of a single file; files exceeding this limit are skipped.
	// 0 means unlimited.
	MaxFileSize int64
	// MaxExtractMillis is the maximum parsing time (ms) for a single file; timed-out files are skipped.
	// 0 means unlimited.
	MaxExtractMillis int64
	// ExcludePatterns is a list of glob patterns to exclude from indexing (relative to repository root).
	ExcludePatterns []string
	// ExcludeTests controls whether conventional test source files are excluded from indexing.
	ExcludeTests bool
	// TransformRules is a list of content transform rules, applied in declared order.
	TransformRules []TransformRule
	// RepoPrefix is the canonical name-and-workspace-relative-realpath identity within WorkspaceID.
	RepoPrefix string
	// WorkspaceID is the hard-boundary slug of the graph, identifying the owning workspace.
	WorkspaceID string
	// EnableFuncShape controls whether to keep function parameter/generic parameter/closure nodes.
	EnableFuncShape bool
	// EnableTypeShape controls whether to keep type alias/composition edges.
	EnableTypeShape bool
	// EnableConstants controls whether to keep constant/enum member nodes.
	EnableConstants bool
	// EnableConcurrency controls whether to keep concurrency edges.
	EnableConcurrency bool
	// EnablePubSub controls whether to keep message queue topic nodes and related edges.
	EnablePubSub bool
	// DisableValueFlow skips parser value-flow propagation while retaining call and API flow extraction.
	DisableValueFlow bool
	// ParserOptions controls optional parser stages, including crash-isolated workers.
	ParserOptions pipeline.ExtractOptions
	// FullValueFlowCandidates enables full value flow for selected callable IDs.
	FullValueFlowCandidates []string
	// CrashIsolation controls whether to isolate tree-sparsing parsing into a subprocess.
	CrashIsolation bool
	// EnableLSP controls whether to enable LSP language server-assisted parsing.
	EnableLSP bool
	// EnableTSTypes controls whether to enable tree-sitter-based language type analysis.
	EnableTSTypes bool
	// EnableGoAnalysis controls whether to enable the compiler-level Go type analysis provider.
	EnableGoAnalysis bool
	// RouteMapMode selects project-level Go route extraction: off, auto, or force.
	RouteMapMode string
	// SemanticEnrichmentEnabled controls the overall Phase 2 semantic enrichment flow.
	SemanticEnrichmentEnabled bool
	// EnableSCIP controls whether to enable SCIP semantic indexing-assisted parsing.
	EnableSCIP bool
	// HTTPClientAliases is a list of custom HTTP client function aliases.
	HTTPClientAliases []string
	// FriendProjects grants selected projects access to internal declarations in an owning project.
	FriendProjects map[string][]string
	// BuildIdentityProvider resolves explicit assembly and compilation-module identities.
	BuildIdentityProvider buildidentity.Provider
	// Progress receives non-blocking indexing progress events when configured.
	Progress func(IndexProgress)
}

// ExclusionSpec converts the legacy indexer exclusion fields into one policy specification.
func (cfg IndexConfig) ExclusionSpec() excludes.PolicySpec {
	spec := excludes.DefaultPolicySpec()
	spec.Patterns = append([]string(nil), cfg.ExcludePatterns...)
	spec.ExcludeTests = cfg.ExcludeTests
	return spec
}

// workerCount returns the configured count or the logical CPU count for non-positive values.
func workerCount(maxWorkers int) int {
	if maxWorkers > 0 {
		return maxWorkers
	}
	return runtime.NumCPU()
}

// DefaultConfig returns a ready-to-use default configuration.
func DefaultConfig() IndexConfig {
	return IndexConfig{
		MaxWorkers:                0,
		EnableFuncShape:           true,
		EnableTypeShape:           true,
		EnableConstants:           true,
		EnableConcurrency:         true,
		EnablePubSub:              true,
		CrashIsolation:            true,
		EnableLSP:                 true,
		EnableGoAnalysis:          true,
		RouteMapMode:              "auto",
		SemanticEnrichmentEnabled: true,
		EnableSCIP:                true,
		BuildIdentityProvider:     buildidentity.NewManifestProvider(),
	}
}

// ApplyFullValueFlowCandidates returns a configuration with candidate-scoped full value flow enabled.
func ApplyFullValueFlowCandidates(cfg IndexConfig, candidates []string) IndexConfig {
	cfg.FullValueFlowCandidates = append([]string(nil), candidates...)
	if len(candidates) > 0 {
		options := cloneParserOptions(cfg.ParserOptions)
		if options.EnabledStages == nil {
			options.EnabledStages = make(map[pipeline.StageID]bool)
		}
		options.EnabledStages[pipeline.StageFullValueFlow] = true
		options.FullValueFlowCandidates = normalizeParserCandidates(localCandidateIDs(candidates))
		cfg.ParserOptions = options
	}
	return cfg
}

// cloneParserOptions copies parser stage maps and value-flow options.
func cloneParserOptions(options pipeline.ExtractOptions) pipeline.ExtractOptions {
	cloned := pipeline.ExtractOptions{
		DisabledStages:             make(map[pipeline.StageID]bool, len(options.DisabledStages)),
		EnabledStages:              make(map[pipeline.StageID]bool, len(options.EnabledStages)),
		MaxFullValueFlowEdges:      options.MaxFullValueFlowEdges,
		MaxFullValueFlowCandidates: options.MaxFullValueFlowCandidates,
		MaxFullValueFlowComplexity: options.MaxFullValueFlowComplexity,
		MaxFullValueFlowLoopDepth:  options.MaxFullValueFlowLoopDepth,
		FullValueFlowCandidates:    append([]string(nil), options.FullValueFlowCandidates...),
	}
	for stage, disabled := range options.DisabledStages {
		cloned.DisabledStages[stage] = disabled
	}
	for stage, enabled := range options.EnabledStages {
		cloned.EnabledStages[stage] = enabled
	}
	return cloned
}

// normalizeParserCandidates removes empty and duplicate parser IDs.
func normalizeParserCandidates(candidates []string) []string {
	seen := make(map[string]struct{}, len(candidates))
	result := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}
		if _, ok := seen[candidate]; ok {
			continue
		}
		seen[candidate] = struct{}{}
		result = append(result, candidate)
	}
	return result
}

// localCandidateIDs converts post-index node IDs into parser owner IDs.
func localCandidateIDs(candidates []string) []string {
	result := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		toNode := basetypes.ToNodeFromID(candidate)
		if toNode.Name == "" || toNode.FilePath == "" {
			result = append(result, candidate)
			continue
		}
		toNode.ID = ""
		toNode.QualName = ""
		toNode.Language = ""
		toNode.ArgCount = nil
		toNode.IsResolved = true
		result = append(result, toNode.ToNodeID())
	}
	return result
}
