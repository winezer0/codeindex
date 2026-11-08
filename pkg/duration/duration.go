package duration

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

const (
	invalidDurationMessage  = "duration: invalid duration %q: %w"
	negativeDurationMessage = "duration: duration %q cannot be negative"
	nilTargetMessage        = "duration: duration target is nil"
	stringRequiredMessage   = "duration: duration must be a string: %w"
)

// Duration represents a serialized non-negative execution duration.
type Duration time.Duration

// ParseDuration parses a non-negative duration.
func ParseDuration(value string) (Duration, error) {
	normalized := strings.ReplaceAll(strings.TrimSpace(value), "min", "m")
	parsed, err := time.ParseDuration(normalized)
	if err != nil {
		return 0, fmt.Errorf(invalidDurationMessage, value, err)
	}
	if parsed < 0 {
		return 0, fmt.Errorf(negativeDurationMessage, value)
	}
	return Duration(parsed), nil
}

// Value returns the standard-library duration.
func (d Duration) Value() time.Duration { return time.Duration(d) }

// String returns the canonical duration string.
func (d Duration) String() string { return time.Duration(d).String() }

// MarshalJSON serializes a duration string.
func (d Duration) MarshalJSON() ([]byte, error) { return json.Marshal(d.String()) }

// UnmarshalJSON parses a duration string.
func (d *Duration) UnmarshalJSON(data []byte) error {
	if d == nil {
		return fmt.Errorf(nilTargetMessage)
	}
	if bytes.Equal(data, []byte("null")) {
		*d = 0
		return nil
	}
	var value string
	if err := json.Unmarshal(data, &value); err != nil {
		return fmt.Errorf(stringRequiredMessage, err)
	}
	return d.UnmarshalText([]byte(value))
}

// MarshalText serializes a duration string.
func (d Duration) MarshalText() ([]byte, error) { return []byte(d.String()), nil }

// UnmarshalText parses a duration string.
func (d *Duration) UnmarshalText(text []byte) error {
	if d == nil {
		return fmt.Errorf(nilTargetMessage)
	}
	parsed, err := ParseDuration(string(text))
	if err != nil {
		return err
	}
	*d = parsed
	return nil
}
