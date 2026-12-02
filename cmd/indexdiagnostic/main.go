package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"runtime"
	"runtime/pprof"
	"strconv"
	"time"

	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/indexprep"
	"github.com/winezer0/codeindex/indexprogress"
)

const (
	diagnosticHeapProcess           = "diagnostic"
	diagnosticNoSemanticEnvironment = "CODEINDEX_DIAGNOSTIC_NO_SEMANTIC"
	diagnosticDefaultMode           = "semantic_default"
	diagnosticNoSemanticMode        = "no_semantic"
	diagnosticModeError             = "invalid diagnostic no-semantic setting"
)

type diagnosticAnalysisConfig struct {
	Mode                string
	EnableSemanticPhase bool
	EnableGoAnalysis    bool
	EnableLSP           bool
	EnableSCIP          bool
}

type eventRecord struct {
	Phase     string
	Operation string
	Execution int
	State     indexprogress.State
	Completed int
	Total     int
	Unit      string
	Workers   int
	ElapsedMS int64
	At        string
}

type resultSummary struct {
	AnalysisConfig   diagnosticAnalysisConfig
	Worker           *indexprep.WorkerResourceUsage
	HeapProcess      string
	ElapsedMS        int64
	Error            string
	IndexTimeout     bool
	Files            int
	Nodes            int
	Edges            int
	ResolverPasses   int
	IndexDurationMS  int64
	Quality          any
	FailedFiles      []string
	FileErrors       []indexer.IndexError
	QuarantinedFiles int
	SkippedFiles     int
	HeapAllocBytes   uint64
	HeapSysBytes     uint64
	TotalAllocBytes  uint64
	OutputBytes      int64
}

func main() {
	if handled, err := runProfiledDiagnosticWorker(os.Args[1:], os.Stdin, os.Stdout); handled {
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		return
	}
	if len(os.Args) != 7 {
		panic("usage: indexdiagnostic root output cpu-profile heap-profile event-log summary-json")
	}
	root, output := os.Args[1], os.Args[2]
	cpuPath, heapPath, eventPath, summaryPath := os.Args[3], os.Args[4], os.Args[5], os.Args[6]
	options, err := indexprep.WorkerOptionsFromEnvironment()
	if err != nil {
		panic(err)
	}
	request, analysisConfig, err := diagnosticRequest(root, os.Getenv(diagnosticNoSemanticEnvironment))
	if err != nil {
		panic(err)
	}
	cpuFile, err := os.Create(cpuPath)
	if err != nil {
		panic(err)
	}
	if !options.Enabled {
		if err := pprof.StartCPUProfile(cpuFile); err != nil {
			panic(err)
		}
	}
	eventFile, err := os.Create(eventPath)
	if err != nil {
		panic(err)
	}
	encoder := json.NewEncoder(eventFile)
	start := time.Now()
	publisher := indexprogress.NewPublisher(func(event indexprogress.Event) {
		record := eventRecord{
			Phase: event.Phase, Operation: event.Operation, Execution: event.Execution,
			State: event.State, Completed: event.Completed, Total: event.Total,
			Unit: event.Unit, Workers: event.Workers, ElapsedMS: event.Elapsed.Milliseconds(),
			At: time.Now().Format(time.RFC3339Nano),
		}
		if encodeErr := encoder.Encode(record); encodeErr != nil {
			fmt.Fprintln(os.Stderr, "event log:", encodeErr)
		}
		fmt.Fprintf(os.Stderr, "EVENT %s#%d %s %d/%d %s elapsed=%s\n",
			event.Operation, event.Execution, event.State, event.Completed, event.Total,
			event.Unit, event.Elapsed.Round(time.Second))
	})
	request.OutputPath = output
	request.Staging = indexprep.StagingNew
	request.IndexConfig.ProgressPublisher = publisher
	result, indexErr := indexprep.GenerateWithWorker(context.Background(), request, options)
	elapsed := time.Since(start)
	if !options.Enabled {
		pprof.StopCPUProfile()
	}
	_ = cpuFile.Close()
	_ = eventFile.Close()
	runtime.GC()
	mem := runtime.MemStats{}
	runtime.ReadMemStats(&mem)
	summary := resultSummary{
		AnalysisConfig: analysisConfig,
		Worker:         result.Worker,
		HeapProcess:    diagnosticHeapProcess,
		ElapsedMS:      elapsed.Milliseconds(),
		IndexTimeout:   errors.Is(indexErr, indexprep.ErrIndexTimeout),
		HeapAllocBytes: mem.HeapAlloc, HeapSysBytes: mem.HeapSys, TotalAllocBytes: mem.TotalAlloc,
	}
	if indexErr != nil {
		summary.Error = indexErr.Error()
	}
	if result.Index != nil {
		summary.Files = result.Index.FileCount
		summary.Nodes = result.Index.NodeCount
		summary.Edges = result.Index.EdgeCount
		summary.ResolverPasses = result.Index.ResolverPassCount
		summary.IndexDurationMS = result.Index.DurationMs
		summary.Quality = result.Index.Quality
		summary.FailedFiles = result.Index.FailedFiles
		summary.FileErrors = result.Index.Errors
		summary.QuarantinedFiles = result.Index.QuarantinedFiles
		summary.SkippedFiles = result.Index.SkippedFiles
	}
	if info, statErr := os.Stat(output); statErr == nil {
		summary.OutputBytes = info.Size()
	}
	heapFile, heapErr := os.Create(heapPath)
	if heapErr == nil {
		heapErr = pprof.WriteHeapProfile(heapFile)
		_ = heapFile.Close()
	}
	if heapErr != nil {
		summary.Error += " heap-profile=" + heapErr.Error()
	}
	summaryFile, err := os.Create(summaryPath)
	if err != nil {
		panic(err)
	}
	if err := json.NewEncoder(summaryFile).Encode(summary); err != nil {
		panic(err)
	}
	_ = summaryFile.Close()
	payload, _ := json.Marshal(summary)
	fmt.Printf("SUMMARY_JSON=%s\n", payload)
	if indexErr != nil {
		os.Exit(2)
	}
}

// diagnosticRequest keeps native defaults unless the isolated no-semantic mode is selected.
func diagnosticRequest(root, setting string) (indexprep.Request, diagnosticAnalysisConfig, error) {
	request := indexprep.DefaultRequest(root)
	disabled := false
	if setting != "" {
		var err error
		disabled, err = strconv.ParseBool(setting)
		if err != nil {
			return indexprep.Request{}, diagnosticAnalysisConfig{}, fmt.Errorf("%s: %w", diagnosticModeError, err)
		}
	}
	mode := diagnosticDefaultMode
	if disabled {
		mode = diagnosticNoSemanticMode
		request.IndexConfig.EnableSemanticPhase = false
		request.IndexConfig.EnableGoAnalysis = false
		request.IndexConfig.EnableLSP = false
		request.IndexConfig.EnableSCIP = false
	}
	config := request.IndexConfig
	return request, diagnosticAnalysisConfig{
		Mode: mode, EnableSemanticPhase: config.EnableSemanticPhase,
		EnableGoAnalysis: config.EnableGoAnalysis, EnableLSP: config.EnableLSP, EnableSCIP: config.EnableSCIP,
	}, nil
}
