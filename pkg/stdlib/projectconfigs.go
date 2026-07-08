package stdlib

// ProjectConfigFiles 返回通用项目配置文件列表，用于检测项目根目录。
func ProjectConfigFiles() []string {
	return []string{
		"go.mod",         // Go
		"Cargo.toml",     // Rust
		"package.json",   // TypeScript / JavaScript
		"pyproject.toml", // Python
		"pom.xml",        // Java / Kotlin
		"build.gradle",   // Gradle (Java/Kotlin)
		"build.gradle.kts",
		"Gemfile",  // Ruby
		"mix.exs",  // Elixir
		"*.csproj", // C# / .NET
	}
}
