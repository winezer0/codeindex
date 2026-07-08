package tokenize

import (
	"strings"
	"unicode"
)

// Tokenize 将字符串切分为可用于检索的分词，切分规则包含：
// - 驼峰命名分隔（getUserById → [get, user, by, id]）
// - 下划线命名分隔（get_user_by_id → [get, user, by, id]）
// - 路径分隔符（internal/auth/token.go → [internal, auth, token, go]）
// - 点号分隔符（UserService.FindUser → [user, service, find, user]）
//
// 所有分词统一转为小写，长度小于2个字符的分词会被直接丢弃。
func Tokenize(s string) []string {
	var tokens []string
	var current []rune

	flush := func() {
		if len(current) >= 2 {
			tokens = append(tokens, strings.ToLower(string(current)))
		}
		current = current[:0]
	}

	runes := []rune(s)
	for i, r := range runes {
		switch {
		case r == '_' || r == '/' || r == '.' || r == ':' || r == '-' || r == ' ':
			flush()
		case unicode.IsUpper(r):
			if len(current) > 0 {
				prev := current[len(current)-1]
				// camelCase: lowercase followed by uppercase → split
				if unicode.IsLower(prev) {
					flush()
				}
				// ALLCAPS followed by uppercase+lowercase → split before the last uppercase
				// e.g. HTMLParser: H-T-M-L-P → flush "HTML" before "P"
				if unicode.IsUpper(prev) && i+1 < len(runes) && unicode.IsLower(runes[i+1]) {
					flush()
				}
			}
			current = append(current, r)
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			current = append(current, r)
		default:
			flush()
		}
	}
	flush()

	if tokens == nil {
		tokens = []string{}
	}
	return tokens
}

// TokenizeQuery 会对搜索查询进行分词，保留所有分词（包括可能有意义的短词，如“go”或“js”）。
func TokenizeQuery(s string) []string {
	var tokens []string
	var current []rune

	flush := func() {
		if len(current) > 0 {
			tokens = append(tokens, strings.ToLower(string(current)))
		}
		current = current[:0]
	}

	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
			current = append(current, r)
		} else {
			flush()
		}
	}
	flush()
	return tokens
}
