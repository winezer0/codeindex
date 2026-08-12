// Package sast contains built-in static application security rules.
package sast

import (
	"fmt"

	"github.com/winezer0/codeindex/others/astquery/detector"
)

type Detector = detector.Detector
type Registry = detector.Registry
type ruleSpec = detector.RuleSpec

const (
	CategorySAST        = detector.CategorySAST
	CategoryHygiene     = detector.CategoryHygiene
	CategoryCorrectness = detector.CategoryCorrectness
	CategoryPerformance = detector.CategoryPerformance
	CategoryReview      = detector.CategoryReview
)

// UnsafePatternDetectors lists legacy rules exposed by unsafe-pattern analysis.
var UnsafePatternDetectors = []string{
	"panic-in-library",
	"unsafe-rust-unwrap",
	"unsafe-rust-panic-macro",
	"unsafe-rust-assert-macro",
	"unsafe-rust-block",
	"unsafe-python-assert",
	"unsafe-js-throw",
}

// Register adds all built-in SAST rules to registry.
func Register(registry *detector.Registry) error {
	if registry == nil {
		return fmt.Errorf("rules/sast: nil registry")
	}

	registerLegacyRules(registry)
	registerGoRules(registry)
	registerJavaRules(registry)
	registerJavaScriptRules(registry)
	registerPHPRules(registry)
	registerPythonRules(registry)
	registerRubyRules(registry)
	registerRustRules(registry)
	return nil
}

// registerLegacyRules registers rules shared by multiple languages.
func registerLegacyRules(registry *Registry) {
	registry.MustRegister(detectorErrorNotWrapped())
	registry.MustRegister(detectorSQLStringConcat())
	registry.MustRegister(detectorWeakCrypto())
	registry.MustRegister(detectorPanicInLibrary())
	registry.MustRegister(detectorGoroutineWithoutRecover())
	registry.MustRegister(detectorHTTPClientNoTimeout())
	registry.MustRegister(detectorHardcodedSecret())
	registry.MustRegister(detectorEmptyCatch())
	registry.MustRegister(detectorJavaStringEquality())
	registry.MustRegister(detectorPythonMutableDefault())
	registry.MustRegister(detectorRustUnwrap())
	registry.MustRegister(detectorRustPanicMacro())
	registry.MustRegister(detectorRustAssertMacro())
	registry.MustRegister(detectorRustUnsafeBlock())
	registry.MustRegister(detectorPythonAssert())
	registry.MustRegister(detectorJSThrowInProd())
}

// registerGoRules registers Go-specific SAST rules.
func registerGoRules(registry *Registry) {
	registerGoCommandExecution(registry)
	registerGoTLSInsecure(registry)
	registerGoTemplateUnsafe(registry)
	registerGoJWTNone(registry)
	registerGoFilepathTraversal(registry)
	registerGoBcryptCost(registry)
	registerGoMathRandForCrypto(registry)
	registerGoCSRFDisable(registry)
	registerGoSSRFAuditHook(registry)
	registerGoCORSAllowAll(registry)
	registerGoXMLDecoderNoEntity(registry)
	registerGoSQLOpenWithHardcodedDSN(registry)
	registerGoOSChmodWorldWritable(registry)
	registerGoEnvGetenvSensitive(registry)
	registerGoExpvarPublishAuditHook(registry)
}

// registerJavaRules registers Java-specific SAST rules.
func registerJavaRules(registry *Registry) {
	registerJavaCommandExecution(registry)
	registerJavaWeakCrypto(registry)
	registerJavaInsecureSSL(registry)
	registerJavaXMLDecoder(registry)
	registerJavaSQLConcat(registry)
	registerJavaRandom(registry)
	registerJavaJWTNone(registry)
	registerJavaServletXSS(registry)
	registerJavaProcessBuilder(registry)
	registerJavaTrustAllCerts(registry)
	registerJavaSecretLiteralAnnotation(registry)
}

// registerJavaScriptRules registers JavaScript and TypeScript SAST rules.
func registerJavaScriptRules(registry *Registry) {
	registerJSEvalFunction(registry)
	registerJSDangerousSinks(registry)
	registerJSReactDangerouslySetHTML(registry)
	registerJSChildProcessExec(registry)
	registerJSRequireWithVariable(registry)
	registerJSCookieFlags(registry)
	registerJSCORSWildcard(registry)
	registerJSPostMessageWildcard(registry)
	registerJSWeakCryptoSubtle(registry)
	registerJSMathRandomForToken(registry)
	registerJSNoTLSReject(registry)
	registerJSJWTNone(registry)
	registerJSDocumentWrite(registry)
	registerJSTargetBlankNoopener(registry)
	registerJSLocationAssignUserInput(registry)
}

// registerPHPRules registers PHP-specific SAST rules.
func registerPHPRules(registry *Registry) {
	registerPHPEval(registry)
	registerPHPShellExec(registry)
	registerPHPUnserialize(registry)
	registerPHPSQLConcat(registry)
	registerPHPWeakHash(registry)
	registerPHPFileInclude(registry)
	registerPHPEchoUserInput(registry)
	registerPHPPregReplaceE(registry)
	registerPHPMySQLDeprecated(registry)
	registerPHPCURLNoVerify(registry)
}

// registerPythonRules registers Python SAST rules.
func registerPythonRules(registry *Registry) {
	registerPythonInjection(registry)
	registerPythonDeserialisation(registry)
	registerPythonSubprocess(registry)
	registerPythonCryptoWeakHash(registry)
	registerPythonCryptoWeakCipher(registry)
	registerPythonCryptoModeECB(registry)
	registerPythonNetwork(registry)
	registerPythonSSLTLS(registry)
	registerPythonXML(registry)
	registerPythonDjango(registry)
	registerPythonFlask(registry)
	registerPythonJinja(registry)
	registerPythonSQLi(registry)
	registerPythonHardcoded(registry)
	registerPythonRandom(registry)
	registerPythonFilesystem(registry)
	registerPythonArchive(registry)
	registerPythonImports(registry)
	registerPythonLogging(registry)
	registerPythonRequests(registry)
	registerPythonParamiko(registry)
	registerPythonExceptionHandling(registry)
	registerPythonBanditExtras(registry)
	registerPythonCryptoKeys(registry)
	registerPythonFrameworkExtras(registry)
	registerPythonMongoRedis(registry)
	registerPythonTryExceptPass(registry)
	registerPythonRequestsTimeout(registry)
	registerPythonHTTPSConnection(registry)
	registerPythonCElementTreeImport(registry)
	registerPythonTempnam(registry)
	registerPythonPyCryptoDeprecated(registry)
	registerPythonSSLNoVersion(registry)
	registerPythonLinuxCmdWildcard(registry)
	registerPythonMarkupSafe(registry)
	registerPythonJsonPickle(registry)
	registerPythonCGIDeprecated(registry)
	registerPythonHardcodedAssignment(registry)
	registerPythonSubprocessNoShellAudit(registry)
	registerPythonNumpyRandomSeed(registry)
}

// registerRubyRules registers Ruby-specific SAST rules.
func registerRubyRules(registry *Registry) {
	registerRubyEval(registry)
	registerRubyYAMLMarshal(registry)
	registerRubyOpen3(registry)
	registerRubyConstantize(registry)
	registerRubyMassAssignment(registry)
	registerRubyRailsSendFile(registry)
	registerRubyRailsHTMLSafe(registry)
	registerRubyDigestWeakHash(registry)
	registerRubyOpenURIRedirect(registry)
	registerRubyExecBacktick(registry)
}

// registerRustRules registers Rust-specific SAST rules.
func registerRustRules(registry *Registry) {
	registerRustCommandShell(registry)
	registerRustWeakCryptoCrate(registry)
	registerRustHttpInsecure(registry)
	registerRustMemForget(registry)
	registerRustTransmute(registry)
	registerRustEnvFromUser(registry)
	registerRustStdRandForCrypto(registry)
}

// registerSAST registers rule specifications in the supplied registry.
func registerSAST(registry *Registry, items ...ruleSpec) {
	for _, item := range items {
		registry.MustRegister(item.ToDetector())
	}
}
