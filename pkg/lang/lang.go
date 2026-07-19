// Package lang 提供跨语言的语义特征抽象，供索引器、解析器、解析器统一使用。
//
// lang.Normalize 是代码基中所有语言字符串的标准转换入口，确保一致比较。
package lang

import "strings"

// ID 是标准化后的语言标识符。
// 所有公共 API 接受原始语言字符串并内部 Normalize，因此调用方无需预转换。
type ID string

// Normalize 将原始语言名称（提取器 Language() 返回值、Node.Language
// 字符串等）转换为规范 ID。对不同来源的不一致命名归一：
//
//	"javascript" / "js" / "JS"              → "javascript"
//	"typescript" / "ts" / "TS"              → "typescript"
//	"csharp" / "c_sharp" / "c# / "cs"      → "csharp"
//	"cpp" / "c++" / "cxx" / "CPP"          → "cpp"
//	"golang" / "go"                         → "go"
//	其他按小写原样返回
func Normalize(raw string) ID {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "javascript", "js":
		return "javascript"
	case "typescript", "ts":
		return "typescript"
	case "csharp", "c_sharp", "c#", "cs":
		return "csharp"
	case "cpp", "c++", "cxx":
		return "cpp"
	case "golang", "go":
		return "go"
	case "python", "py":
		return "python"
	case "ruby", "rb":
		return "ruby"
	case "rust", "rs":
		return "rust"
	default:
		return ID(strings.ToLower(raw))
	}
}

// String 返回 ID 的字符串形式。
func (id ID) String() string { return string(id) }

const (
	Go           ID = "go"
	Java            = "java"
	JavaScript      = "javascript"
	TypeScript      = "typescript"
	Python          = "python"
	Ruby            = "ruby"
	Rust            = "rust"
	C               = "c"
	Cpp             = "cpp"
	CSharp          = "csharp"
	Dart            = "dart"
	Kotlin          = "kotlin"
	PHP             = "php"
	Scala           = "scala"
	Groovy          = "groovy"
	Swift           = "swift"
	KotlinScript    = "kotlin"
	ObjC            = "objc"
	Zig             = "zig"
)
