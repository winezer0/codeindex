// Package validation 提供契约验证功能。
package validation

import (
	"fmt"
	"net/url"

	"github.com/winezer0/codeindex/contracts2"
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
