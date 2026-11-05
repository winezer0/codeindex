package calltarget

import (
	"strings"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/stdlib"
	langimports "github.com/winezer0/parser/languages/langutils/imports"
)

// catalogReceiverPackage projects JVM symbol imports through existing unit and catalog normalization.
func catalogReceiverPackage(language, packagePath, receiverType string) string {
	if language != basetypes.LanguageJava && language != basetypes.LanguageKotlin {
		return packagePath
	}
	hint := langimports.ImportCodeUnitHint(language, packagePath, receiverType, basetypes.ImportBindingKindNamed)
	return stdlib.CanonicalPackagePath(language, strings.ReplaceAll(hint.LogicalPath, "/", "."))
}
