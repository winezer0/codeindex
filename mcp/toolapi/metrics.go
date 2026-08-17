package toolapi

import (
	"sort"
	"sync"
	"time"

	contract "github.com/winezer0/codeindex/tools/toolscontract"
)

const metricsWindowCapacity = 256

type invocationMetric struct {
	duration     time.Duration
	scannedNodes int
	scannedEdges int
	error        bool
	reason       string
}

type toolMetricWindow struct {
	backend       string
	executionPath string
	samples       []invocationMetric
	next          int
}

type performanceMetrics struct {
	mu      sync.Mutex
	windows map[string]*toolMetricWindow
}

// PerformanceReport 返回有界窗口内的工具性能聚合，不包含查询参数或源码。
type PerformanceReport struct {
	WindowCapacity int               `json:"window_capacity"`
	Tools          []ToolPerformance `json:"tools,omitempty"`
}

// ToolPerformance 描述单个工具的执行成本聚合，不代表代码质量或漏洞结论。
type ToolPerformance struct {
	ToolName          string         `json:"tool_name"`
	Backend           string         `json:"backend"`
	ExecutionPath     string         `json:"execution_path"`
	Calls             int            `json:"calls"`
	Errors            int            `json:"errors"`
	P50DurationMicros int64          `json:"p50_duration_micros"`
	P95DurationMicros int64          `json:"p95_duration_micros"`
	ScannedNodes      int64          `json:"scanned_nodes"`
	ScannedEdges      int64          `json:"scanned_edges"`
	Truncations       map[string]int `json:"truncations,omitempty"`
}

func newPerformanceMetrics() *performanceMetrics {
	return &performanceMetrics{windows: make(map[string]*toolMetricWindow)}
}

func (m *performanceMetrics) record(tool Tool, metric invocationMetric) {
	m.mu.Lock()
	defer m.mu.Unlock()
	window := m.windows[tool.Name]
	if window == nil {
		window = &toolMetricWindow{backend: tool.backend, executionPath: tool.executionPath}
		m.windows[tool.Name] = window
	}
	if len(window.samples) < metricsWindowCapacity {
		window.samples = append(window.samples, metric)
		return
	}
	window.samples[window.next] = metric
	window.next = (window.next + 1) % metricsWindowCapacity
}

func (m *performanceMetrics) report() PerformanceReport {
	m.mu.Lock()
	defer m.mu.Unlock()
	report := PerformanceReport{WindowCapacity: metricsWindowCapacity}
	for name, window := range m.windows {
		report.Tools = append(report.Tools, summarizeWindow(name, window))
	}
	sort.SliceStable(report.Tools, func(i, j int) bool { return report.Tools[i].ToolName < report.Tools[j].ToolName })
	return report
}

func summarizeWindow(name string, window *toolMetricWindow) ToolPerformance {
	result := ToolPerformance{
		ToolName: name, Backend: window.backend, ExecutionPath: window.executionPath,
		Calls: len(window.samples), Truncations: make(map[string]int),
	}
	durations := make([]int64, 0, len(window.samples))
	for _, sample := range window.samples {
		durations = append(durations, sample.duration.Microseconds())
		result.ScannedNodes += int64(sample.scannedNodes)
		result.ScannedEdges += int64(sample.scannedEdges)
		if sample.error {
			result.Errors++
		}
		if sample.reason != "" {
			result.Truncations[sample.reason]++
		}
	}
	if len(result.Truncations) == 0 {
		result.Truncations = nil
	}
	sort.Slice(durations, func(i, j int) bool { return durations[i] < durations[j] })
	result.P50DurationMicros = percentile(durations, 50)
	result.P95DurationMicros = percentile(durations, 95)
	return result
}

func percentile(sortedValues []int64, percent int) int64 {
	if len(sortedValues) == 0 {
		return 0
	}
	index := (percent*len(sortedValues) + 99) / 100
	return sortedValues[index-1]
}

func resultScanStats(result any) (int, int, string) {
	switch value := result.(type) {
	case contract.FileSummaryResult:
		return value.ScannedNodes, value.ScannedEdges, value.TruncationReason
	case contract.CallQueryResult:
		return value.ScannedNodes, value.ScannedEdges, value.TruncationReason
	case contract.CallPathResult:
		return value.ScannedNodes, value.ScannedEdges, value.TruncationReason
	case contract.FlowBetweenResult:
		return value.ScannedNodes, value.ScannedEdges, value.TruncationReason
	case contract.DataflowPathsResult:
		return value.ScannedNodes, value.ScannedEdges, value.TruncationReason
	case contract.DependencyImpactResult:
		return value.ScannedNodes, value.ScannedEdges, value.TruncationReason
	case contract.ReachableSinksResult:
		return value.ScannedNodes, value.ScannedEdges, value.TruncationReason
	case contract.SourceSinkCandidatesResult:
		return value.ScannedNodes, value.ScannedEdges, value.TruncationReason
	default:
		return 0, 0, ""
	}
}
