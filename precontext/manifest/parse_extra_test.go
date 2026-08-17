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

func TestParseGemfile(t *testing.T) {
	specs := ParseGemfile([]byte("gem \"rails\", \"~> 7.0\"\ngem \"rspec\", \"~> 3.0\", group: :test\n"))
	if len(specs) != 2 || specs[0].Path != "rails" || specs[1].Path != "rspec" || specs[1].Indirect {
		t.Fatalf("unexpected ruby specs: %#v", specs)
	}
	if ParseGemfileName([]byte("spec.name = \"example-gem\"")) != "example-gem" {
		t.Fatal("ruby project name was not detected")
	}
}

func TestParseMixExs(t *testing.T) {
	specs := ParseMixExs([]byte("defp deps do\n  [{:phoenix, \"~> 1.7\"}, {:credo, \"~> 1.7\", only: :dev}]\nend"))
	if len(specs) != 2 || specs[0].Path != "credo" || !specs[0].Indirect || specs[1].Path != "phoenix" || specs[1].Indirect {
		t.Fatalf("unexpected elixir specs: %#v", specs)
	}
	if ParseMixProjectName([]byte("project do\n  [app: :example_app]\nend")) != "example_app" {
		t.Fatal("elixir project name was not detected")
	}
}
