package testdata_indexer_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/resolver"
	"github.com/winezer0/parser/basetypes"
	"gopkg.in/yaml.v3"
)

type businessChainSuite struct {
	Version int                 `yaml:"version"`
	Cases   []businessChainCase `yaml:"cases"`
}
type businessChainCase struct {
	Name      string              `yaml:"name"`
	Language  string              `yaml:"language"`
	Fixture   string              `yaml:"fixture"`
	Expected  businessCaseMetrics `yaml:"expected"`
	Edges     []businessChainEdge `yaml:"edges"`
	Forbidden []businessChainEdge `yaml:"forbidden"`
}
type businessCaseMetrics struct {
	Confirmed     int `yaml:"confirmed"`
	Candidate     int `yaml:"candidate"`
	Unresolved    int `yaml:"unresolved"`
	Wrong         int `yaml:"wrong_binding"`
	Missing       int `yaml:"missing"`
	ForbiddenHits int `yaml:"forbidden_hits"`
}
type businessChainEdge struct {
	From businessNodeSelector `yaml:"from"`
	To   businessNodeSelector `yaml:"to"`
}
type businessNodeSelector struct {
	File     string `yaml:"file" json:"file"`
	Name     string `yaml:"name" json:"name"`
	TypeName string `yaml:"type_name" json:"type_name,omitempty"`
}
type businessEdgeResult struct {
	From          businessNodeSelector `json:"from"`
	To            businessNodeSelector `json:"to"`
	Status        string               `json:"status"`
	ActualTargets []string             `json:"actual_targets,omitempty"`
	Forbidden     bool                 `json:"forbidden,omitempty"`
}
type businessCaseResult struct {
	Name          string                     `json:"name"`
	Language      string                     `json:"language"`
	Fixture       string                     `json:"fixture"`
	Confirmed     int                        `json:"confirmed"`
	Candidate     int                        `json:"candidate"`
	Unresolved    int                        `json:"unresolved"`
	Wrong         int                        `json:"wrong_binding"`
	Missing       int                        `json:"missing"`
	ForbiddenHits int                        `json:"forbidden_hits"`
	Resolution    resolver.ResolutionMetrics `json:"resolution"`
	Edges         []businessEdgeResult       `json:"edges"`
}

func TestIndexer_BusinessChainEvaluation(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real business-chain evaluation in short mode")
	}
	codeindexRoot := indexerGoRepoRootDir(t)
	suite := loadBusinessChainSuite(t, otherFixturePath("codeindex-testdata-indexer", "business_chains.yaml"))
	testdataRoot := otherFixturePath("")
	results := make([]businessCaseResult, 0, len(suite.Cases))
	for _, testCase := range suite.Cases {
		t.Run(testCase.Name, func(t *testing.T) {
			edges, nodes, _, _, _, failed, _, _ := indexerRun(t, filepath.Join(testdataRoot, filepath.FromSlash(testCase.Fixture)))
			require.Zero(t, failed)
			result := evaluateBusinessCase(t, testCase, nodes, edges)
			result.Resolution = resolver.SummarizeResolutionMetrics(edges, 0)
			t.Logf("confirmed=%d candidate=%d unresolved=%d wrong=%d missing=%d forbidden_hits=%d", result.Confirmed, result.Candidate, result.Unresolved, result.Wrong, result.Missing, result.ForbiddenHits)
			for _, edge := range result.Edges {
				t.Logf("%s:%s -> %s:%s status=%s actual=%v", edge.From.File, edge.From.Name, edge.To.File, edge.To.Name, edge.Status, edge.ActualTargets)
			}
			require.Equal(t, testCase.Expected, result.metrics(), "business-chain baseline changed; inspect the generated report")
			results = append(results, result)
		})
	}
	writeBusinessChainReport(t, codeindexRoot, results)
}
func loadBusinessChainSuite(t *testing.T, path string) businessChainSuite {
	t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	var suite businessChainSuite
	require.NoError(t, yaml.Unmarshal(raw, &suite))
	require.Equal(t, 1, suite.Version)
	require.NotEmpty(t, suite.Cases)
	return suite
}
func evaluateBusinessCase(t *testing.T, testCase businessChainCase, nodes []*basetypes.Node, edges []*basetypes.Edge) businessCaseResult {
	t.Helper()
	result := businessCaseResult{Name: testCase.Name, Language: testCase.Language, Fixture: testCase.Fixture}
	byID := make(map[string]*basetypes.Node, len(nodes))
	for _, node := range nodes {
		if node != nil {
			byID[node.ID] = node
		}
	}
	for _, expected := range testCase.Edges {
		from := findBusinessNode(nodes, expected.From)
		to := findBusinessNode(nodes, expected.To)
		edgeResult := businessEdgeResult{Status: "missing"}
		if from == nil {
			edgeResult.ActualTargets = []string{"source_selector_not_found"}
		} else if to == nil {
			edgeResult.ActualTargets = []string{"target_selector_not_found"}
		} else {
			edgeResult = classifyBusinessEdge(from, to, edges, byID)
		}
		edgeResult.From, edgeResult.To = expected.From, expected.To
		result.Edges = append(result.Edges, edgeResult)
		switch edgeResult.Status {
		case "confirmed":
			result.Confirmed++
		case "candidate":
			result.Candidate++
		case "unresolved":
			result.Unresolved++
		case "wrong_binding":
			result.Wrong++
		default:
			result.Missing++
		}
	}
	for _, forbidden := range testCase.Forbidden {
		from := findBusinessNode(nodes, forbidden.From)
		to := findBusinessNode(nodes, forbidden.To)
		if from == nil || to == nil {
			continue
		}
		edgeResult := classifyBusinessEdge(from, to, edges, byID)
		if edgeResult.Status != "confirmed" && edgeResult.Status != "candidate" {
			continue
		}
		edgeResult.From, edgeResult.To, edgeResult.Forbidden = forbidden.From, forbidden.To, true
		result.Edges = append(result.Edges, edgeResult)
		result.ForbiddenHits++
	}
	return result
}
func (result businessCaseResult) metrics() businessCaseMetrics {
	return businessCaseMetrics{
		Confirmed: result.Confirmed, Candidate: result.Candidate, Unresolved: result.Unresolved,
		Wrong: result.Wrong, Missing: result.Missing, ForbiddenHits: result.ForbiddenHits,
	}
}
func findBusinessNode(nodes []*basetypes.Node, selector businessNodeSelector) *basetypes.Node {
	var match *basetypes.Node
	for _, node := range nodes {
		if node == nil || node.Name != selector.Name || (selector.TypeName != "" && node.TypeName != selector.TypeName) {
			continue
		}
		if filepath.Base(node.FilePath) == selector.File {
			if match != nil {
				return nil
			}
			match = node
		}
	}
	return match
}
func classifyBusinessEdge(from, to *basetypes.Node, edges []*basetypes.Edge, byID map[string]*basetypes.Node) businessEdgeResult {
	result := businessEdgeResult{Status: "missing"}
	var unresolved bool
	for _, edge := range edges {
		if edge == nil || edge.Kind != basetypes.EdgeCalls || edge.From != from.ID {
			continue
		}
		target := basetypes.ToNodeFromID(edge.To)
		if target.IsResolved && target.ID == to.ID {
			result.Status = "confirmed"
			return result
		}
		for _, candidateID := range businessCandidateIDs(edge) {
			if candidateID == to.ID {
				result.Status = "candidate"
				result.ActualTargets = append(result.ActualTargets, describeBusinessNode(byID[candidateID]))
			}
		}
		calledName := target.Method
		if calledName == "" {
			calledName = target.Name
		}
		if calledName != to.Name {
			continue
		}
		if target.IsResolved && target.ID != to.ID {
			result.Status = "wrong_binding"
			result.ActualTargets = append(result.ActualTargets, describeBusinessNode(byID[target.ID]))
		} else if !target.IsResolved {
			unresolved = true
		}
	}
	if result.Status == "candidate" || result.Status == "wrong_binding" {
		return result
	}
	if unresolved {
		result.Status = "unresolved"
	}
	return result
}
func businessCandidateIDs(edge *basetypes.Edge) []string {
	if edge == nil || edge.Meta == nil {
		return nil
	}
	evidence, err := basetypes.DecodeCandidateEvidence(edge.Meta[basetypes.MetaCandidateEvidence])
	if err != nil {
		return nil
	}
	ids := make([]string, 0, len(evidence))
	for _, candidate := range evidence {
		ids = append(ids, candidate.CandidateID)
	}
	return ids
}
func describeBusinessNode(node *basetypes.Node) string {
	if node == nil {
		return "unknown"
	}
	parts := []string{filepath.Base(node.FilePath), node.TypeName, node.Name}
	return strings.Join(parts, ":")
}
func writeBusinessChainReport(t *testing.T, codeindexRoot string, results []businessCaseResult) {
	t.Helper()
	raw, err := json.MarshalIndent(results, "", "  ")
	require.NoError(t, err)
	outDir := filepath.Join(codeindexRoot, "testdata-indexer-results")
	require.NoError(t, os.MkdirAll(outDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(outDir, "business-chain-evaluation.json"), raw, 0o644))
}
