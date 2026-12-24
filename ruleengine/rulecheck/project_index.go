package rulecheck

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

func validateSampleFiles(files []SampleFile) ([]SampleFile, error) {
	if len(files) == 0 {
		return nil, fmt.Errorf("sample requires at least one file")
	}
	normalized := make([]SampleFile, 0, len(files))
	seen := make(map[string]struct{}, len(files))
	for _, file := range files {
		file.Path = filepath.ToSlash(strings.TrimSpace(file.Path))
		if file.Path == "" || filepath.IsAbs(file.Path) || filepath.VolumeName(file.Path) != "" {
			return nil, fmt.Errorf("sample file path must be relative: %q", file.Path)
		}
		clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(file.Path)))
		if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
			return nil, fmt.Errorf("sample file path escapes the sample root: %q", file.Path)
		}
		key := strings.ToLower(clean)
		if _, exists := seen[key]; exists {
			return nil, fmt.Errorf("duplicate sample file path %q", clean)
		}
		seen[key] = struct{}{}
		file.Path = clean
		normalized = append(normalized, file)
	}
	return normalized, nil
}

func sourceFiles(files []SampleFile, extensions []string) []SampleFile {
	result := make([]SampleFile, 0, len(files))
	for _, file := range files {
		extension := strings.ToLower(filepath.Ext(file.Path))
		for _, supported := range extensions {
			if strings.EqualFold(extension, supported) {
				result = append(result, file)
				break
			}
		}
	}
	return result
}

func indexSampleProject(ctx context.Context, files []SampleFile) ([]*toolscontract.NodeInfo, error) {
	root, err := os.MkdirTemp("", "mgsast-rulecheck-*")
	if err != nil {
		return nil, fmt.Errorf("create temporary sample project: %w", err)
	}
	defer os.RemoveAll(root)

	for _, file := range files {
		target := filepath.Join(root, filepath.FromSlash(file.Path))
		relative, err := filepath.Rel(root, target)
		if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return nil, fmt.Errorf("sample file path escapes temporary root: %q", file.Path)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return nil, fmt.Errorf("create sample directory for %q: %w", file.Path, err)
		}
		if err := os.WriteFile(target, file.Code, 0o600); err != nil {
			return nil, fmt.Errorf("write sample file %q: %w", file.Path, err)
		}
	}

	graph := graph_memory.New()
	config := indexer.DefaultConfig()
	config.MaxWorkers = 1
	config.CrashIsolation = false
	config.EnableLSP = false
	config.EnableGoAnalysis = false
	config.EnableSCIP = false
	config.EnableTSTypes = false
	config.EnableSemanticPhase = false
	config.DisableValueFlow = true
	config.RouteMapMode = "off"
	index, err := indexer.New(graph, indexer.NewRegistry(), config, nil)
	if err != nil {
		return nil, fmt.Errorf("create temporary project indexer: %w", err)
	}
	defer index.Close()
	if _, err := index.IndexCtx(ctx, root); err != nil {
		return nil, fmt.Errorf("index temporary project: %w", err)
	}

	indexedNodes, err := graph.QueryNodesContext(ctx, graph_store.NodeQuery{})
	if err != nil {
		return nil, fmt.Errorf("read indexed sample nodes: %w", err)
	}
	nodes := make([]*toolscontract.NodeInfo, 0, len(indexedNodes))
	for _, node := range indexedNodes {
		if node == nil {
			continue
		}
		filePath := node.FilePath
		if filePath != "" {
			if relative, relErr := filepath.Rel(root, filePath); relErr == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
				filePath = filepath.ToSlash(relative)
			}
		}
		nodes = append(nodes, &toolscontract.NodeInfo{
			ID: node.ID, Name: node.Name, QualName: node.QualName, Package: node.PkgName,
			Kind: node.Kind, FilePath: filePath, StartLine: node.StartLine, EndLine: node.EndLine, StartCol: node.StartCol, EndCol: node.EndCol, Language: node.Language,
		})
	}
	return nodes, nil
}
