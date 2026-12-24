// Package rulecheck validates a rule against one or more in-memory code samples.
package rulecheck

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/ruleengine/valueendpoint"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// SampleFile is one relative-path file inside a sample project.
type SampleFile struct {
	Path string
	Code []byte
}

// Sample is an isolated project fixture. A single source file is parsed in
// memory; multiple files are indexed together in a temporary project.
type Sample struct {
	Language string
	Files    []SampleFile
}

// Match describes a configured source/sink pattern matched by the sample.
type Match struct {
	Role    string
	Pattern string
	Name    string
	File    string
	Line    int
}

// Result contains matching feedback. ParseError is populated when a source
// file has syntax errors; Missing lists configured patterns that did not match.
type Result struct {
	RuleName   string
	Passed     bool
	ParseError string
	Matches    []Match
	Missing    []string
	Candidates []string
}

// ValidateSample validates the rule configuration and checks configured
// source/sink patterns against parsed nodes or text. The caller supplies the
// production language extractor for NODE rules.
func ValidateSample(ctx context.Context, current *rule.Rule, sample Sample, extractor basetypes.Extractor) (Result, error) {
	result := Result{}
	if ctx == nil {
		return result, fmt.Errorf("context is required")
	}
	if current == nil {
		return result, fmt.Errorf("rule is required")
	}
	result.RuleName = current.Name
	if err := current.Validate(); err != nil {
		return result, fmt.Errorf("invalid rule %q: %w", current.Name, err)
	}
	if len(configuredPatterns(current)) == 0 {
		return result, fmt.Errorf("rule %q has no source or sink patterns to check", current.Name)
	}
	if strings.TrimSpace(sample.Language) == "" {
		return result, fmt.Errorf("sample language is required")
	}
	files, err := validateSampleFiles(sample.Files)
	if err != nil {
		return result, err
	}

	if current.GetLocate() == rule.LocateCode {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		suffixes, err := current.TextSuffixes()
		if err != nil {
			return result, err
		}
		eligible := eligibleTextFiles(files, suffixes)
		if len(eligible) == 0 {
			return result, fmt.Errorf("sample has no file eligible for rule %q", current.Name)
		}
		checkTextPatterns(ctx, current, eligible, &result)
		if err := ctx.Err(); err != nil {
			return result, err
		}
		result.Passed = requiredRolesMatched(current, result.Matches)
		return result, nil
	}
	if current.GetLocate() != rule.LocateNode {
		return result, fmt.Errorf("unsupported rule locator %q", current.GetLocate())
	}
	if !ruleAllowsLanguage(current, sample.Language) {
		return result, fmt.Errorf("rule %q does not apply to language %q", current.Name, sample.Language)
	}
	if extractor == nil {
		return result, fmt.Errorf("language extractor is required for NODE rules")
	}
	if !strings.EqualFold(extractor.Language(), sample.Language) {
		return result, fmt.Errorf("extractor language %q does not match sample language %q", extractor.Language(), sample.Language)
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}

	var nodes []*toolscontract.NodeInfo
	if len(files) == 1 {
		nodes, result.ParseError = extractSingleFile(extractor, files[0], &result)
		if result.ParseError != "" {
			return result, nil
		}
	} else {
		for _, file := range sourceFiles(files, extractor.Extensions()) {
			if parseError := checkSyntax(extractor, file); parseError != "" {
				result.ParseError = parseError
				return result, nil
			}
		}
		nodes, err = indexSampleProject(ctx, files)
		if err != nil {
			return result, fmt.Errorf("index sample project: %w", err)
		}
		for _, node := range nodes {
			result.Candidates = appendCandidateName(result.Candidates, node.Name)
			result.Candidates = appendCandidateName(result.Candidates, node.QualName)
		}
	}

	checkNodePatterns(current, nodes, &result)
	result.Passed = requiredRolesMatched(current, result.Matches)
	return result, nil
}

func checkSyntax(extractor basetypes.Extractor, file SampleFile) string {
	extracted, err := extractor.Extract(file.Path, file.Code, nil)
	if err != nil {
		return fmt.Sprintf("%s: %v", file.Path, err)
	}
	if extracted == nil {
		return fmt.Sprintf("%s: extractor returned no result", file.Path)
	}
	if extracted.Tree == nil {
		return ""
	}
	defer extracted.Tree.Close()
	if extracted.Tree.HasParseErrors() {
		return fmt.Sprintf("%s: %d syntax error(s)", file.Path, extracted.Tree.CountParseErrors())
	}
	return ""
}

func extractSingleFile(extractor basetypes.Extractor, file SampleFile, result *Result) ([]*toolscontract.NodeInfo, string) {
	extracted, err := extractor.Extract(file.Path, file.Code, nil)
	if err != nil {
		return nil, err.Error()
	}
	if extracted == nil {
		return nil, "extractor returned no result"
	}
	if extracted.Tree != nil {
		defer extracted.Tree.Close()
		if extracted.Tree.HasParseErrors() {
			return nil, fmt.Sprintf("%s: %d syntax error(s)", file.Path, extracted.Tree.CountParseErrors())
		}
	}
	return nodesFromExtraction(extracted, result), ""
}

func nodesFromExtraction(extracted *basetypes.ExtractionResult, result *Result) []*toolscontract.NodeInfo {
	nodes := make([]*toolscontract.NodeInfo, 0, len(extracted.Nodes)+len(extracted.Edges))
	for _, node := range extracted.Nodes {
		if node == nil {
			continue
		}
		qualName := firstNonEmpty(node.QualName, qualifiedName(node.PkgName, node.Name))
		result.Candidates = appendCandidateName(result.Candidates, node.Name)
		result.Candidates = appendCandidateName(result.Candidates, qualName)
		nodes = append(nodes, &toolscontract.NodeInfo{
			ID: node.ID, Name: node.Name, QualName: qualName, Package: node.PkgName,
			FilePath: node.FilePath, StartLine: node.StartLine, EndLine: node.EndLine, StartCol: node.StartCol, EndCol: node.EndCol, Language: node.Language,
		})
	}
	for _, edge := range extracted.Edges {
		if edge == nil {
			continue
		}
		target := basetypes.ToNodeFromID(edge.To)
		if target.Name == "" && target.QualName == "" {
			continue
		}
		qualName := firstNonEmpty(target.QualName, qualifiedName(target.PkgName, firstNonEmpty(target.Name, target.Method)))
		result.Candidates = appendCandidateName(result.Candidates, target.Name)
		result.Candidates = appendCandidateName(result.Candidates, qualName)
		nodes = append(nodes, &toolscontract.NodeInfo{
			ID: target.ID, Name: target.Name, QualName: qualName, Package: target.PkgName,
			FilePath: target.FilePath, StartLine: target.StartLine, StartCol: target.StartCol, Language: target.Language,
		})
	}
	return nodes
}

func checkNodePatterns(current *rule.Rule, nodes []*toolscontract.NodeInfo, result *Result) {
	for _, endpoint := range configuredPatterns(current) {
		var found *toolscontract.NodeInfo
		for _, node := range nodes {
			if valueendpoint.MatchNodePattern(node, endpoint.pattern) {
				found = node
				break
			}
		}
		if found == nil {
			result.Missing = append(result.Missing, endpoint.role+": "+endpoint.pattern)
			continue
		}
		result.Matches = append(result.Matches, Match{
			Role: endpoint.role, Pattern: endpoint.pattern, Name: firstNonEmpty(found.QualName, found.Name),
			File: found.FilePath, Line: found.StartLine,
		})
	}
}

func checkTextPatterns(ctx context.Context, current *rule.Rule, files []SampleFile, result *Result) {
	for _, endpoint := range configuredPatterns(current) {
		if ctx.Err() != nil {
			return
		}
		expression, err := regexp.Compile(endpoint.pattern)
		if err != nil {
			result.Missing = append(result.Missing, endpoint.role+": invalid pattern "+endpoint.pattern)
			continue
		}
		matched := false
		for _, file := range files {
			location := expression.FindIndex(file.Code)
			if location == nil {
				continue
			}
			line := 1 + strings.Count(string(file.Code[:location[0]]), "\n")
			result.Matches = append(result.Matches, Match{
				Role: endpoint.role, Pattern: endpoint.pattern,
				Name: string(file.Code[location[0]:location[1]]), File: file.Path, Line: line,
			})
			matched = true
			break
		}
		if !matched {
			result.Missing = append(result.Missing, endpoint.role+": "+endpoint.pattern)
		}
	}
}

func requiredRolesMatched(current *rule.Rule, matches []Match) bool {
	sourceMatched, sinkMatched := false, false
	for _, match := range matches {
		sourceMatched = sourceMatched || match.Role == "source"
		sinkMatched = sinkMatched || match.Role == "sink"
	}
	return (len(current.Sources) == 0 || sourceMatched) && (len(current.Sinks) == 0 || sinkMatched)
}

type endpointPattern struct{ role, pattern string }

func configuredPatterns(current *rule.Rule) []endpointPattern {
	patterns := make([]endpointPattern, 0, len(current.Sources)+len(current.Sinks))
	for _, pattern := range current.Sources {
		patterns = append(patterns, endpointPattern{role: "source", pattern: pattern})
	}
	for _, pattern := range current.Sinks {
		patterns = append(patterns, endpointPattern{role: "sink", pattern: pattern})
	}
	return patterns
}

func ruleAllowsLanguage(current *rule.Rule, language string) bool {
	if len(current.Languages) == 0 {
		return true
	}
	for _, allowed := range current.Languages {
		if strings.EqualFold(strings.TrimSpace(allowed), strings.TrimSpace(language)) {
			return true
		}
	}
	return false
}

func eligibleTextFiles(files []SampleFile, suffixes []string) []SampleFile {
	eligible := make([]SampleFile, 0, len(files))
	for _, file := range files {
		if ruleAllowsFile(suffixes, file.Path) {
			eligible = append(eligible, file)
		}
	}
	return eligible
}

func ruleAllowsFile(suffixes []string, filePath string) bool {
	if len(suffixes) == 0 {
		return true
	}
	lower := strings.ToLower(filePath)
	for _, suffix := range suffixes {
		if strings.HasSuffix(lower, strings.ToLower(suffix)) {
			return true
		}
	}
	return false
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func qualifiedName(pkgName, name string) string {
	pkgName = strings.TrimSpace(pkgName)
	name = strings.TrimSpace(name)
	if pkgName == "" || name == "" {
		return ""
	}
	return pkgName + "." + name
}

func appendCandidateName(candidates []string, name string) []string {
	name = strings.TrimSpace(name)
	if name == "" {
		return candidates
	}
	for _, candidate := range candidates {
		if candidate == name {
			return candidates
		}
	}
	return append(candidates, name)
}
