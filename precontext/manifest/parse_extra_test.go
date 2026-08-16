package manifest

import "testing"

func TestParseComposerJSON(t *testing.T) {
	specs := ParseComposerJSON([]byte(`{"require":{"symfony/http-kernel":"^6.0","php":">=8.1"},"require-dev":{"phpunit/phpunit":"^10"}}`))
	if len(specs) != 2 || specs[0].Path != "phpunit/phpunit" || specs[1].Path != "symfony/http-kernel" {
		t.Fatalf("unexpected composer specs: %#v", specs)
	}
	if !specs[0].Indirect || specs[1].Indirect {
		t.Fatalf("unexpected composer dependency scopes: %#v", specs)
	}
}

func TestParseGradleDependencies(t *testing.T) {
	source := []byte(`dependencies {
    implementation("org.example:core:1.2.3")
    testImplementation 'org.example:test:4.5.6'
}`)
	specs := ParseGradleDependencies(source)
	if len(specs) != 2 || specs[0].Path != "org.example:core" || specs[1].Path != "org.example:test" {
		t.Fatalf("unexpected gradle specs: %#v", specs)
	}
	if specs[0].Indirect || !specs[1].Indirect {
		t.Fatalf("unexpected gradle dependency scopes: %#v", specs)
	}
}
