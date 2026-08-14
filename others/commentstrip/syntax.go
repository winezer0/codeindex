package commentstrip

import "strings"

type commentSyntax struct {
	lineMarkers       []string
	blockOpen         string
	blockClose        string
	nestedBlock       bool
	longBracket       bool
	quotes            []string
	docLinePrefixes   []string
	docBlockPrefixes  []string
	directivePrefixes []string
}

var languageSyntax = buildLanguageSyntax()

func buildLanguageSyntax() map[string]commentSyntax {
	result := make(map[string]commentSyntax)
	registerSyntax(result, cStyleSyntax, cStyleLanguages...)
	registerSyntax(result, phpSyntax, phpLanguages...)
	registerSyntax(result, hashSyntax, hashLanguages...)
	registerSyntax(result, dashSyntax, dashLanguages...)
	registerSyntax(result, sqlSyntax, sqlLanguages...)
	registerSyntax(result, luaSyntax, luaLanguages...)
	registerSyntax(result, haskellSyntax, haskellLanguages...)
	registerSyntax(result, jsonSyntax, jsonLanguages...)
	registerSyntax(result, markupSyntax, markupLanguages...)
	return result
}

func registerSyntax(registry map[string]commentSyntax, syntax commentSyntax, languages ...string) {
	for _, language := range languages {
		registry[language] = syntax
	}
}

func syntaxForLanguage(language string) (commentSyntax, error) {
	key := normalizeLanguage(language)
	if syntax, ok := languageSyntax[key]; ok {
		return syntax, nil
	}
	return commentSyntax{}, unsupportedLanguage(language)
}

func normalizeLanguage(language string) string {
	key := strings.ToLower(strings.TrimSpace(language))
	if slash := strings.LastIndexAny(key, `/\\`); slash >= 0 {
		key = key[slash+1:]
	}
	if dot := strings.LastIndexByte(key, '.'); dot >= 0 {
		key = key[dot+1:]
	}
	return strings.TrimPrefix(key, ".")
}
