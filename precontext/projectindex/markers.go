// Package projectindex defines project boundary indices and marker lists.
package projectindex

// ProjectMarkers is the list of configuration files that identify project roots.
// During Phase0 project index scanning, any directory containing one of these markers is treated as a project boundary.
var ProjectMarkers = []string{
	"go.mod",         // Go
	"package.json",   // TypeScript / JavaScript / Node.js
	"Cargo.toml",     // Rust
	"pyproject.toml", // Python
	"setup.py",       // Python legacy packaging
	"pom.xml",        // Java / Kotlin (Maven)
	"build.gradle",   // Gradle
	"build.gradle.kts",
	"settings.gradle", // Gradle multi-project root
	"settings.gradle.kts",
	"Gemfile",       // Ruby
	"mix.exs",       // Elixir
	"composer.json", // PHP
}
