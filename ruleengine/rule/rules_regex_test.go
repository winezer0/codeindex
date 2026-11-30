package rule

import "testing"

func TestValidateLanguages(t *testing.T) {
	tests := []struct {
		name      string
		languages []string
		wantError bool
	}{
		{name: "unspecified"},
		{name: "canonical", languages: []string{"go"}},
		{name: "alias", languages: []string{"golang"}},
		{name: "unknown", languages: []string{"unknown"}, wantError: true},
		{name: "mixed known and unknown", languages: []string{"go", "unknown"}, wantError: true},
		{name: "explicit empty", languages: []string{""}, wantError: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := (&Rule{Description: "Fixture audit guidance", Locate: "CODE", ConfirmationKind: "data",
				Name: "language-validation", Severity: SeverityHigh, Category: CategorySensitiveDataLeak, Mode: ModeNone,
				Languages: test.languages, Sinks: []string{"password"},
			}).Validate()
			if (err != nil) != test.wantError {
				t.Fatalf("Validate() error = %v, wantError = %t", err, test.wantError)
			}
		})
	}
}

// TestValidateCodeValidRegex tests that valid code patterns pass validation.
func TestValidateCodeValidRegex(t *testing.T) {
	r := &Rule{Description: "Fixture audit guidance", Locate: "CODE", ConfirmationKind: "data",
		Name:     "reg-valid",
		Severity: SeverityHigh,
		Category: CategorySensitiveDataLeak,
		Mode:     ModeNone,
		Sinks:    []string{"AKIA[0-9A-Z]{16}", `\b\d{16}\b`},
	}
	if err := r.Validate(); err != nil {
		t.Errorf("合法 regex 不应返回错误: %v", err)
	}
}

// TestValidateCodeInvalidRegex tests that an invalid code pattern returns an error.
func TestValidateCodeInvalidRegex(t *testing.T) {
	r := &Rule{Description: "Fixture audit guidance", Locate: "CODE", ConfirmationKind: "data",
		Name:  "reg-invalid",
		Mode:  ModeNone,
		Sinks: []string{"[invalid"},
	}
	if err := r.Validate(); err == nil {
		t.Error("invalid regex should error")
	}
}

// TestValidateCodeMultiplePatterns tests that multiple code patterns pass validation.
func TestValidateCodeMultiplePatterns(t *testing.T) {
	r := &Rule{Description: "Fixture audit guidance", Locate: "CODE", ConfirmationKind: "data",
		Name:     "pii-valid",
		Severity: SeverityHigh,
		Category: CategorySensitiveDataLeak,
		Mode:     ModeNone,
		Sinks:    []string{"\\d{4}-\\d{4}-\\d{4}-\\d{4}"},
	}
	if err := r.Validate(); err != nil {
		t.Errorf("合法 PII regex 不应返回错误: %v", err)
	}
}

// TestValidateCodePatternWithSourceMetadata tests that code patterns validate with source metadata.
func TestValidateCodePatternWithSourceMetadata(t *testing.T) {
	r := &Rule{Description: "Fixture audit guidance", Locate: "CODE", ConfirmationKind: "data",
		Name:     "comp-valid",
		Severity: SeverityHigh,
		Category: CategorySensitiveDataLeak,
		Mode:     ModeNone,
		Sources:  []string{"main"},
		Sinks:    []string{"password\\s*[:=]", "sql\\.Open"},
	}
	if err := r.Validate(); err != nil {
		t.Errorf("合法 COMP regex 不应返回错误: %v", err)
	}
}

// TestValidateCodeInvalidPatterns tests that invalid code patterns return an error.
func TestValidateCodeInvalidPatterns(t *testing.T) {
	r := &Rule{Description: "Fixture audit guidance", Locate: "CODE", ConfirmationKind: "data",
		Name:    "comp-invalid",
		Mode:    ModeNone,
		Sources: []string{"main"},
		Sinks:   []string{"[valid", "(unclosed"},
	}
	if err := r.Validate(); err == nil {
		t.Error("invalid COMP regex should error")
	}
}
