package finding

import (
	"github.com/winezer0/codeindex/ruleengine/pathmatch"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

const (
	RuleEvidenceUncertainCode    = "rule_evidence_uncertain"
	RuleEvidenceUncertainMessage = "rule execution completed with unresolved flow evidence"
)

// EvidenceUncertain distinguishes retained semantic gaps from interrupted execution.
// It never upgrades a missing endpoint, failed read, or truncated query.
func (err *RuleExecutionError) EvidenceUncertain() bool {
	if err == nil || err.Cause != nil || err.Discovery != nil || (err.Node == nil && err.Code == nil) {
		return false
	}
	if err.Node != nil {
		n := err.Node
		if !n.Candidates.Incomplete || n.Prepared.Incomplete || n.Prepared.ContextFailure != nil || !uncertainFlow(n.Prepared.SnapshotIdentity, n.Pair, n.Neighborhood, n.Candidates) {
			return false
		}
	}
	if err.Code != nil {
		c := err.Code
		if c.Prepared.Incomplete || c.Prepared.ContextFailure != nil || len(c.Flows) == 0 {
			return false
		}
		uncertain := false
		for _, f := range c.Flows {
			if !uncertainFlow(c.Prepared.SnapshotIdentity, f.Pair, f.Neighborhood, f.Candidates) {
				return false
			}
			uncertain = uncertain || f.Candidates.Incomplete
		}
		if !uncertain {
			return false
		}
	}
	return true
}

func uncertainFlow(snapshot string, pair *pathmatch.PairResult, neighborhood *pathmatch.NeighborhoodResult, candidates pathmatch.Candidates) bool {
	if snapshot == "" || len(candidates.MissingNodeIDs) > 0 || (pair == nil) == (neighborhood == nil) {
		return false
	}
	var evidence toolscontract.FlowEvidence
	if pair != nil {
		if pair.EndpointsIncomplete || len(pair.Pairs) == 0 {
			return false
		}
		evidence = pair.FlowEvidence
	} else {
		if neighborhood.EndpointsIncomplete || len(neighborhood.Roots) == 0 {
			return false
		}
		evidence = neighborhood.FlowEvidence
	}
	if evidence.SnapshotIdentity != snapshot || evidence.Truncated || evidence.TruncationReason != "" || len(evidence.TruncationReasons) > 0 {
		return false
	}
	if candidates.Incomplete && len(evidence.Gaps) == 0 {
		return false
	}
	for _, path := range evidence.Paths {
		if path.Truncated {
			return false
		}
	}
	gaps := make(map[string]bool, len(evidence.Gaps))
	for _, gap := range evidence.Gaps {
		if gap.Truncated {
			return false
		}
		if gap.ID != "" {
			gaps[gap.ID] = true
		}
	}
	retained := func(ids []string) bool {
		if len(ids) == 0 {
			return false
		}
		for _, id := range ids {
			if !gaps[id] {
				return false
			}
		}
		return true
	}
	if pair != nil {
		for _, p := range pair.Pairs {
			if p.SourceID == "" || p.TargetID == "" {
				return false
			}
			switch p.State {
			case toolscontract.FlowPairFound, toolscontract.FlowPairNoPath:
			case toolscontract.FlowPairIncomplete:
				if !retained(p.GapIDs) {
					return false
				}
			default:
				return false
			}
		}
	} else {
		for _, r := range neighborhood.Roots {
			if r.RootID == "" {
				return false
			}
			switch r.State {
			case toolscontract.FlowRootFound, toolscontract.FlowRootNoPath:
			case toolscontract.FlowRootIncomplete:
				if !retained(r.GapIDs) {
					return false
				}
			default:
				return false
			}
		}
	}
	return true
}
