package audit

import "github.com/winezer0/codeindex/parser/basetypes"

// NodeToAudit 把 basetypes.Node 转为 AuditNode（选取审计相关字段）。
func NodeToAudit(n *basetypes.Node) AuditNode {
	if n == nil {
		return AuditNode{}
	}
	return AuditNode{
		ID:          n.ID,
		Kind:        n.Kind,
		Name:        n.Name,
		QualName:    n.QualName,
		FilePath:    n.FilePath,
		StartLine:   n.StartLine,
		EndLine:     n.EndLine,
		Language:    n.Language,
		RepoPrefix:  n.RepoPrefix,
		WorkspaceID: n.WorkspaceID,
		ProjectID:   n.ProjectID,
		Meta:        n.Meta,
	}
}

// NodesToAudit 批量转换。
func NodesToAudit(ns []*basetypes.Node) []AuditNode {
	out := make([]AuditNode, 0, len(ns))
	for _, n := range ns {
		out = append(out, NodeToAudit(n))
	}
	return out
}

// EdgeToAudit 把 basetypes.Edge 转为 AuditEdge，准确度字段一并透传。
func EdgeToAudit(e *basetypes.Edge) AuditEdge {
	if e == nil {
		return AuditEdge{}
	}
	return AuditEdge{
		From:            e.From,
		To:              e.To,
		Kind:            e.Kind,
		FilePath:        e.FilePath,
		Line:            e.Line,
		Origin:          e.Origin,
		Tier:            e.Tier,
		ConfidenceLabel: e.ConfidenceLabel,
		CrossRepo:       e.CrossRepo,
		Context:         e.Context,
		ReturnUsage:     e.ReturnUsage,
		Via:             e.Via,
		Alias:           e.Alias,
		Meta:            e.Meta,
	}
}

// EdgesToAudit 批量转换。
func EdgesToAudit(es []*basetypes.Edge) []AuditEdge {
	out := make([]AuditEdge, 0, len(es))
	for _, e := range es {
		out = append(out, EdgeToAudit(e))
	}
	return out
}

// AuditNodeToBase 反向转换。代理节点字段不回填。
func AuditNodeToBase(a AuditNode) *basetypes.Node {
	return &basetypes.Node{
		ID:          a.ID,
		Kind:        a.Kind,
		Name:        a.Name,
		QualName:    a.QualName,
		FilePath:    a.FilePath,
		StartLine:   a.StartLine,
		EndLine:     a.EndLine,
		Language:    a.Language,
		RepoPrefix:  a.RepoPrefix,
		WorkspaceID: a.WorkspaceID,
		ProjectID:   a.ProjectID,
		Meta:        a.Meta,
	}
}

// AuditEdgeToBase 反向转换。Confidence 不回填（审计视角不可见）。
func AuditEdgeToBase(a AuditEdge) *basetypes.Edge {
	return &basetypes.Edge{
		From:            a.From,
		To:              a.To,
		Kind:            a.Kind,
		FilePath:        a.FilePath,
		Line:            a.Line,
		Origin:          a.Origin,
		Tier:            a.Tier,
		ConfidenceLabel: a.ConfidenceLabel,
		CrossRepo:       a.CrossRepo,
		Context:         a.Context,
		ReturnUsage:     a.ReturnUsage,
		Via:             a.Via,
		Alias:           a.Alias,
		Meta:            a.Meta,
	}
}
