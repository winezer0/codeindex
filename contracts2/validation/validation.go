// Package validation 提供契约验证功能。
package validation

import (
	"fmt"
	"net/url"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/codeindex/contracts2/shape"
)

// Validator 定义契约验证器。
type Validator interface {
	Validate(c contracts2.Contract) error
}

// ValidateAll 验证所有契约。
func ValidateAll(contracts []contracts2.Contract, validators []Validator) []error {
	var errs []error
	for _, c := range contracts {
		for _, v := range validators {
			if err := v.Validate(c); err != nil {
				errs = append(errs, fmt.Errorf("contract %s: %w", c.ID, err))
			}
		}
	}
	return errs
}

// PathValidator 验证路径格式。
type PathValidator struct{}

func (v PathValidator) Validate(c contracts2.Contract) error {
	path, ok := c.Meta["path"].(string)
	if !ok {
		return nil
	}
	if c.Type == contracts2.ContractHTTP {
		if path == "" {
			return fmt.Errorf("empty path")
		}
		if _, err := url.Parse(path); err != nil {
			return fmt.Errorf("invalid path %q: %w", path, err)
		}
	}
	return nil
}

// MethodValidator 验证 HTTP 方法。
type MethodValidator struct {
	ValidMethods map[string]struct{}
}

func NewMethodValidator() MethodValidator {
	return MethodValidator{
		ValidMethods: map[string]struct{}{
			"GET": {}, "POST": {}, "PUT": {}, "DELETE": {}, "PATCH": {},
			"HEAD": {}, "OPTIONS": {}, "ANY": {}, "CALL": {},
		},
	}
}

func (v MethodValidator) Validate(c contracts2.Contract) error {
	method, ok := c.Meta["method"].(string)
	if !ok {
		return nil
	}
	if _, valid := v.ValidMethods[method]; !valid {
		return fmt.Errorf("unknown method %q", method)
	}
	return nil
}

// ConfidenceValidator 验证置信度范围。
type ConfidenceValidator struct {
	MinConfidence float64
}

func (v ConfidenceValidator) Validate(c contracts2.Contract) error {
	if c.Confidence < v.MinConfidence {
		return fmt.Errorf("confidence %f below minimum %f", c.Confidence, v.MinConfidence)
	}
	return nil
}

// Severity 表示问题严重程度。
type Severity string

const (
	SeverityBreaking Severity = "breaking"
	SeverityWarning  Severity = "warning"
	SeverityInfo     Severity = "info"
)

// ContractIssue 表示检测到的一个契约问题。
type ContractIssue struct {
	ContractID string   `json:"contract_id"`
	Severity   Severity `json:"severity"`
	Kind       string   `json:"kind"`
	Message    string   `json:"message"`
	Field      string   `json:"field,omitempty"`
	Provider   string   `json:"provider,omitempty"`
	Consumer   string   `json:"consumer,omitempty"`
}

// ShapeLookup 根据符号 ID 查找 Shape。
type ShapeLookup func(symbolID string) *shape.Shape

// Validate 对注册表内的契约做配对校验，返回发现的问题列表。
// 包含 orphan 检测 + 字段级 diff (如果有 Shape 信息)。
func Validate(reg *contracts2.Registry, lookup ShapeLookup) []ContractIssue {
	var issues []ContractIssue

	all := reg.All()
	byGroup := make(map[string][]contracts2.Contract)
	for _, c := range all {
		key := string(c.Type) + "|" + c.EffectiveWorkspace()
		byGroup[key] = append(byGroup[key], c)
	}

	for _, group := range byGroup {
		providers := filterByRole(group, contracts2.RoleProvider)
		consumers := filterByRole(group, contracts2.RoleConsumer)

		issues = append(issues, detectOrphans(providers, consumers)...)
		issues = append(issues, diffPairs(providers, consumers, lookup)...)
	}

	return issues
}

// filterByRole 按角色过滤契约列表。
func filterByRole(list []contracts2.Contract, role contracts2.Role) []contracts2.Contract {
	var out []contracts2.Contract
	for _, c := range list {
		if c.Role == role {
			out = append(out, c)
		}
	}
	return out
}

// detectOrphans 检测没有配对 provider 或 consumer 的契约。
func detectOrphans(providers, consumers []contracts2.Contract) []ContractIssue {
	var issues []ContractIssue
	if len(providers) > 0 && len(consumers) == 0 {
		for _, p := range providers {
			issues = append(issues, ContractIssue{
				ContractID: p.ID,
				Severity:   SeverityWarning,
				Kind:       "orphan_provider",
				Message:    fmt.Sprintf("provider %s has no consumer in workspace", p.ID),
				Provider:   p.ID,
			})
		}
	}
	if len(consumers) > 0 && len(providers) == 0 {
		for _, c := range consumers {
			issues = append(issues, ContractIssue{
				ContractID: c.ID,
				Severity:   SeverityWarning,
				Kind:       "orphan_consumer",
				Message:    fmt.Sprintf("consumer %s has no provider in workspace", c.ID),
				Consumer:   c.ID,
			})
		}
	}
	return issues
}

// diffPairs 对 provider/consumer 配对做字段级 diff。
func diffPairs(providers, consumers []contracts2.Contract, lookup ShapeLookup) []ContractIssue {
	var issues []ContractIssue
	for _, p := range providers {
		for _, c := range consumers {
			issues = append(issues, diffContractPair(p, c, lookup)...)
		}
	}
	return issues
}

// diffContractPair 对比单个 provider-consumer 对。
func diffContractPair(provider, consumer contracts2.Contract, lookup ShapeLookup) []ContractIssue {
	var issues []ContractIssue
	if lookup == nil {
		return issues
	}

	pShape := lookup(provider.SymbolID)
	cShape := lookup(consumer.SymbolID)
	if pShape == nil || cShape == nil {
		return issues
	}

	pReq, pResp := splitShapeFields(pShape)
	cReq, cResp := splitShapeFields(cShape)

	reqChanges := diffFieldLists(pReq, cReq)
	for _, ch := range reqChanges {
		sev, kind, msg := classifyRequestChange(ch)
		issues = append(issues, ContractIssue{
			ContractID: consumer.ID,
			Severity:   sev,
			Kind:       kind,
			Message:    msg,
			Field:      ch.Field,
			Provider:   provider.ID,
			Consumer:   consumer.ID,
		})
	}

	respChanges := diffFieldLists(pResp, cResp)
	for _, ch := range respChanges {
		sev, kind, msg := classifyResponseChange(ch)
		issues = append(issues, ContractIssue{
			ContractID: consumer.ID,
			Severity:   sev,
			Kind:       kind,
			Message:    msg,
			Field:      ch.Field,
			Provider:   provider.ID,
			Consumer:   consumer.ID,
		})
	}

	return issues
}

// splitShapeFields 将 Shape 字段按请求/响应分组。
// 约定: Shape 的 JSONShape 中 "direction" 标记区分 request/response。
// 无标记时，所有字段视为 request 字段。
func splitShapeFields(s *shape.Shape) (req, resp []shape.ShapeField) {
	if s == nil {
		return nil, nil
	}
	direction := ""
	if d, ok := s.JSONShape["direction"].(string); ok {
		direction = d
	}
	if direction == "response" {
		return nil, s.Fields
	}
	return s.Fields, nil
}

// classifyRequestChange 判定请求字段变更的严重程度。
// 约定: consumer 是新版本 (期望的字段集), provider 是旧版本 (实际提供的字段集)。
func classifyRequestChange(ch fieldChange) (Severity, string, string) {
	switch ch.Change {
	case "in_to_not_from":
		return SeverityBreaking, "field_added",
			fmt.Sprintf("required request field %q added: consumer does not pass it", ch.Field)
	case "in_from_not_to":
		return SeverityInfo, "field_removed",
			fmt.Sprintf("request field %q removed", ch.Field)
	case "type_changed":
		if canAssign(ch.ToType, ch.FromType) {
			return SeverityInfo, "type_changed",
				fmt.Sprintf("request field %q type changed %s -> %s (compatible)", ch.Field, ch.FromType, ch.ToType)
		}
		return SeverityWarning, "type_changed",
			fmt.Sprintf("request field %q type changed %s -> %s (incompatible)", ch.Field, ch.FromType, ch.ToType)
	}
	return SeverityInfo, "", ""
}

// classifyResponseChange 判定响应字段变更的严重程度。
// 约定: consumer 是新版本 (期望的字段集), provider 是旧版本 (实际提供的字段集)。
func classifyResponseChange(ch fieldChange) (Severity, string, string) {
	switch ch.Change {
	case "in_from_not_to":
		return SeverityInfo, "field_added",
			fmt.Sprintf("response field %q added", ch.Field)
	case "in_to_not_from":
		return SeverityBreaking, "field_removed",
			fmt.Sprintf("response field %q removed: consumer may depend on it", ch.Field)
	case "type_changed":
		if canAssign(ch.ToType, ch.FromType) {
			return SeverityInfo, "type_changed",
				fmt.Sprintf("response field %q type changed %s -> %s (compatible)", ch.Field, ch.FromType, ch.ToType)
		}
		return SeverityBreaking, "type_changed",
			fmt.Sprintf("response field %q type changed %s -> %s (incompatible)", ch.Field, ch.FromType, ch.ToType)
	}
	return SeverityInfo, "", ""
}
