package rule

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"

	"gopkg.in/yaml.v3"
)

const (
	ruleDefinitionTrailingData       = "rule: JSON definition contains trailing data"
	legacyConfirmationField          = "verify"
	ruleDefinitionLegacyConfirmation = "rule: field verify has been removed; use confirmation_kind instead"
)

// UnmarshalYAML rejects obsolete and unknown rule fields instead of silently ignoring them.
func (r *Rule) UnmarshalYAML(node *yaml.Node) error {
	var fields map[string]yaml.Node
	if err := node.Decode(&fields); err != nil {
		return err
	}
	if _, exists := fields[legacyConfirmationField]; exists {
		return errors.New(ruleDefinitionLegacyConfirmation)
	}
	type definition Rule
	data, err := yaml.Marshal(node)
	if err != nil {
		return err
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	var value definition
	if err := decoder.Decode(&value); err != nil {
		return err
	}
	*r = Rule(value)
	return nil
}

// UnmarshalJSON enforces the same rule field contract on HTTP requests and JSON imports.
func (r *Rule) UnmarshalJSON(data []byte) error {
	var fields map[string]json.RawMessage
	if err := json.NewDecoder(bytes.NewReader(data)).Decode(&fields); err != nil {
		return err
	}
	if _, exists := fields[legacyConfirmationField]; exists {
		return errors.New(ruleDefinitionLegacyConfirmation)
	}
	type definition Rule
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var value definition
	if err := decoder.Decode(&value); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		if err != nil {
			return err
		}
		return errors.New(ruleDefinitionTrailingData)
	}
	*r = Rule(value)
	return nil
}
