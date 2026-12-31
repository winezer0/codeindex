package indexer_test

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
	"github.com/winezer0/parser/tsmgr"
)

type httpLanguageFixture struct {
	language string
	clients  []string
}

// TestHTTPMultiLanguageCandidates checks HTTP facts across languages and graph backends.
func TestHTTPMultiLanguageCandidates(t *testing.T) {
	fixtures := []httpLanguageFixture{
		{"javascript", []string{"fetch", "axios", "http", "https"}},
		{"typescript", []string{"fetch", "axios", "http", "https"}},
		{"python", []string{"requests", "httpx", "urllib"}},
		{"php", []string{"curl", "guzzle"}},
		{"csharp", []string{"httpClient", "restSharp"}},
		{"rust", []string{"reqwest", "ureq"}},
		{"java", []string{"jdk", "okhttp", "apache"}},
		{"kotlin", []string{"okhttp", "ktor"}},
		{"c", []string{"easy", "multi"}},
		{"cpp", []string{"easy", "multi", "cpr"}},
	}
	if testing.Short() {
		// Keep browser, Python, JVM, and Rust HTTP contracts in the fast gate.
		quickLanguages := map[string]struct{}{"typescript": {}, "python": {}, "rust": {}, "java": {}}
		quickFixtures := make([]httpLanguageFixture, 0, len(quickLanguages))
		for _, fixture := range fixtures {
			if _, ok := quickLanguages[fixture.language]; ok {
				quickFixtures = append(quickFixtures, fixture)
			}
		}
		fixtures = quickFixtures
	}
	sqliteLanguages := map[string]struct{}{"typescript": {}, "python": {}, "java": {}, "rust": {}}
	for _, fixture := range fixtures {
		fixture := fixture
		t.Run(fixture.language, func(t *testing.T) {
			t.Parallel()
			t.Run("memory", func(t *testing.T) { checkHTTPLanguageBackend(t, fixture, "memory") })
			if _, checkSQLite := sqliteLanguages[fixture.language]; checkSQLite && (!testing.Short() || fixture.language == "typescript") {
				t.Run("sqlite", func(t *testing.T) { checkHTTPLanguageBackend(t, fixture, "sqlite") })
			}
		})
	}
}

// checkHTTPLanguageBackend verifies direct indexing, queries, and exact reopen equality.
func checkHTTPLanguageBackend(t *testing.T, fixture httpLanguageFixture, backend string) {
	t.Helper()
	store, reopen := callableParameterStore(t, backend)
	started := time.Now()
	idx := newHTTPFixtureIndexer(t, store, fixture.language)
	logIndexerTestPhase(t, "initialize", started)
	started = time.Now()
	indexed, err := idx.IndexCtx(t.Context(), otherFixturePath("full-value-flow/external-http/"+fixture.language))
	logIndexerTestPhase(t, "index", started)
	require.NoError(t, err)
	require.Empty(t, indexed.FailedFiles, "%+v", indexed.Errors)
	nodes := graph_testutil.AllNodes(t, t.Context(), store)
	edges := graph_testutil.AllEdges(t, t.Context(), store)
	if backend == "memory" {
		started = time.Now()
		logHTTPGraphObservation(t, store, fixture.language)
		checkHTTPLanguageQueries(t, store, fixture)
		logIndexerTestPhase(t, "backend_query", started)
	}
	require.NoError(t, idx.Close())
	started = time.Now()
	store = reopen()
	require.ElementsMatch(t, nodes, graph_testutil.AllNodes(t, t.Context(), store))
	require.ElementsMatch(t, edges, graph_testutil.AllEdges(t, t.Context(), store))
	logIndexerTestPhase(t, "backend_reopen", started)
	// SQLite runs the complete query contract after a real reopen, while Memory
	// checks it before close and repeats one representative query on the clone.
	if backend == "sqlite" || fixture.language == "typescript" {
		started = time.Now()
		logHTTPGraphObservation(t, store, fixture.language)
		checkHTTPLanguageQueries(t, store, fixture)
		logIndexerTestPhase(t, "reopened_query", started)
	}
}

func logIndexerTestPhase(t *testing.T, phase string, started time.Time) {
	t.Helper()
	if os.Getenv("MGCODESEC_TEST_TIMINGS") == "1" {
		t.Logf("INDEXER_TEST_PHASE phase=%s elapsed_ms=%d", phase, time.Since(started).Milliseconds())
	}
}

// newHTTPFixtureIndexer shares native HTTP fixture configuration and language runtime evidence.
func newHTTPFixtureIndexer(t *testing.T, store graph_store.ContextGraphWriter, language string) *indexer.Indexer {
	t.Helper()
	options := pipeline.FullValueFlowOptions()
	cfg := DefaultConfig()
	cfg.ParserOptions = options
	if language == "javascript" || language == "typescript" {
		cfg.RuntimeEnvironment = basetypes.RuntimeBrowserNode
	}
	registry := tsmgr.NewRegistry()
	registry.RegisterAllWithOptions(options)
	idx, err := indexer.New(store, registry, cfg, fixtureTestLogger(t))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, idx.Close()) })
	return idx
}

// checkHTTPLanguageQueries checks actual value endpoints and independent-object counterexamples.
func checkHTTPLanguageQueries(t *testing.T, store graph_store.Store, fixture httpLanguageFixture) {
	nodes := graph_testutil.AllNodes(t, t.Context(), store)
	engine, err := traverse.NewEngine(t.Context(), store)
	require.NoError(t, err)
	if fixture.language == "rust" {
		checkHTTPRustQueries(t, store, engine)
	}
	for _, client := range fixture.clients {
		source := languageBaselineEndpoint(t, nodes, client+"Input", true)
		target := languageBaselineEndpoint(t, nodes, client+"Out", false)
		if model := exactHTTPClientModel(fixture.language, client); model != "" {
			checkHTTPLanguagePair(t, engine, source, target, false)
			checkHTTPExactClient(t, store, engine, target, model)
			continue
		}
		checkHTTPLanguagePair(t, engine, source, target, true)
	}
	for _, prefix := range map[string][]string{"java": {"stateIsolated", "stateLate"}, "csharp": {"ctorIsolated"}, "fasthttp": {"doIsolated", "doLate", "homonym"}}[fixture.language] {
		source := languageBaselineEndpoint(t, nodes, prefix+"Input", true)
		target := languageBaselineEndpoint(t, nodes, prefix+"Out", false)
		checkHTTPLanguagePair(t, engine, source, target, false)
	}
	if fixture.language == "javascript" || fixture.language == "typescript" {
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "streamInput", true), languageBaselineEndpoint(t, nodes, "streamOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "plainStreamInput", true), languageBaselineEndpoint(t, nodes, "plainStreamOut", false), false)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "plainStreamResponse", false), languageBaselineEndpoint(t, nodes, "plainStreamOut", false), true)
		checkHTTPStreamExternalSource(t, store, engine, languageBaselineEndpoint(t, nodes, "plainStreamOut", false), fixture.language+".fetch.response")
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "cancelInput", true), languageBaselineEndpoint(t, nodes, "cancelOut", false), true)
		for _, name := range []string{"eventDataOut", "eventErrorOut", "eventUnknownOut"} {
			checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "eventInput", true), languageBaselineEndpoint(t, nodes, name, false), true)
		}
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "eventInput", true), languageBaselineEndpoint(t, nodes, "eventIsolatedOut", false), false)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "eventInput", true), languageBaselineEndpoint(t, nodes, "eventEndOut", false), false)
		checkHTTPConsumerResult(t, store, fixture.language+".fetch.content", languageBaselineEndpoint(t, nodes, "binaryOut", false))
		checkHTTPExactClient(t, store, engine, languageBaselineEndpoint(t, nodes, "binaryOut", false), fixture.language+".fetch.response")
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "binaryInput", true), languageBaselineEndpoint(t, nodes, "binaryOut", false), false)
		checkHTTPPartialFieldModel(t, store, fixture.language+".axios.fields", "data")
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "axiosConfigInput", true), languageBaselineEndpoint(t, nodes, "axiosConfigOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "pending", false), languageBaselineEndpoint(t, nodes, "pendingOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "configuredInput", true), languageBaselineEndpoint(t, nodes, "configuredOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "decodedInput", true), languageBaselineEndpoint(t, nodes, "decodedOut", false), false)
		checkHTTPFieldCandidate(t, engine, languageBaselineEndpoint(t, nodes, "value", false), languageBaselineEndpoint(t, nodes, "decodedOut", false))
	}
	if fixture.language == "python" {
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "urllibPartialInput", true), languageBaselineEndpoint(t, nodes, "urllibPartialOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "urllibCustomInput", true), languageBaselineEndpoint(t, nodes, "urllibCustomOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "urllibContextInput", true), languageBaselineEndpoint(t, nodes, "urllibContextOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "urllibContextCustomInput", true), languageBaselineEndpoint(t, nodes, "urllibContextCustomOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "urllibContextInput", true), languageBaselineEndpoint(t, nodes, "urllibContextOtherOut", false), false)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "urllibPartialInput", true), languageBaselineEndpoint(t, nodes, "urllibOtherOut", false), false)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "hookInput", true), languageBaselineEndpoint(t, nodes, "hookOut", false), false)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "jsonInput", true), languageBaselineEndpoint(t, nodes, "jsonOut", false), false)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "httpxJsonInput", true), languageBaselineEndpoint(t, nodes, "httpxJsonOut", false), false)
		checkHTTPFieldCandidate(t, engine, languageBaselineEndpoint(t, nodes, "decodedRequest", false), languageBaselineEndpoint(t, nodes, "jsonOut", false))
		checkHTTPFieldCandidate(t, engine, languageBaselineEndpoint(t, nodes, "decodedHttpx", false), languageBaselineEndpoint(t, nodes, "httpxJsonOut", false))
	}
	if fixture.language == "java" {
		checkHTTPStreamExternalSource(t, store, engine, languageBaselineEndpoint(t, nodes, "streamBufferOut", false), "java.httpresponse.body")
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "streamBufferUrl", true), languageBaselineEndpoint(t, nodes, "streamBufferOut", false), false)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "javaParamInput", true), languageBaselineEndpoint(t, nodes, "javaParamOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "javaParamInput", true), languageBaselineEndpoint(t, nodes, "javaParamAliased", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "javaBufferInput", true), languageBaselineEndpoint(t, nodes, "javaBufferOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "javaBufferInput", true), languageBaselineEndpoint(t, nodes, "javaBufferAfter", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "javaBufferInput", true), languageBaselineEndpoint(t, nodes, "javaBufferBefore", false), false)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "javaBufferInput", true), languageBaselineEndpoint(t, nodes, "javaBufferOther", false), false)
	}
	if fixture.language == "php" {
		edges := graph_testutil.AllEdges(t, t.Context(), store)
		byID := httpNodesByID(nodes)
		checkPHPOptionBooleanEvidence(t, edges, byID)
		checkPHPOptionContentModeEvidence(t, edges, byID)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "guzzleAsyncInput", true), languageBaselineEndpoint(t, nodes, "guzzleAsyncOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "guzzleLocalInput", true), languageBaselineEndpoint(t, nodes, "guzzleCustomOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "guzzleVersionInput", true), languageBaselineEndpoint(t, nodes, "guzzleVersionOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "guzzleRefInput", true), languageBaselineEndpoint(t, nodes, "guzzleRefOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "guzzleAliasInput", true), languageBaselineEndpoint(t, nodes, "guzzleAliasOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "guzzleOptionsInput", true), languageBaselineEndpoint(t, nodes, "guzzleOptionsOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "guzzleIncrementalInput", true), languageBaselineEndpoint(t, nodes, "guzzleIncrementalOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "curlFirstInput", true), languageBaselineEndpoint(t, nodes, "curlFirstOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "curlFirstInput", true), languageBaselineEndpoint(t, nodes, "curlSecondOut", false), false)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "curlSecondInput", true), languageBaselineEndpoint(t, nodes, "curlFirstOut", false), false)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "curlReuseInput", true), languageBaselineEndpoint(t, nodes, "curlReuseNextOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "curlReuseNext", true), languageBaselineEndpoint(t, nodes, "curlReuseNextOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "curlParamNext", true), languageBaselineEndpoint(t, nodes, "curlParamOut", false), true)
		for _, target := range []string{"curlOptionFirstOut", "curlOptionLastOut"} {
			checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "curlOptionInput", true), languageBaselineEndpoint(t, nodes, target, false), true)
		}
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "curlOptionInput", true), languageBaselineEndpoint(t, nodes, "curlOptionFalseOut", false), false)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "curlOptionInput", true), languageBaselineEndpoint(t, nodes, "curlOptionEcho", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "curlArrayInput", true), languageBaselineEndpoint(t, nodes, "curlArrayOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "curlArrayInput", true), languageBaselineEndpoint(t, nodes, "curlArrayOther", false), false)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "curlArrayTransfer", true), languageBaselineEndpoint(t, nodes, "curlArrayOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "curlArrayLiteralTrueInput", true), languageBaselineEndpoint(t, nodes, "curlArrayLiteralTrueOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "curlArrayLiteralFalseInput", true), languageBaselineEndpoint(t, nodes, "curlArrayLiteralFalseOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "curlArrayLiteralFalseInput", true), languageBaselineEndpoint(t, nodes, "curlArrayLiteralFalseResult", false), false)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "curlArrayMultiTrueInput", true), languageBaselineEndpoint(t, nodes, "curlArrayMultiTrueOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "curlArrayMultiFalseInput", true), languageBaselineEndpoint(t, nodes, "curlArrayMultiFalseOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "curlArrayMultiFalseInput", true), languageBaselineEndpoint(t, nodes, "curlArrayMultiFalseResult", false), false)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "curlArrayUnknownInput", true), languageBaselineEndpoint(t, nodes, "curlArrayUnknownOut", false), true)
		for _, input := range []string{"summarySeed", "summaryFirst", "summarySecond"} {
			checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, input, true), languageBaselineEndpoint(t, nodes, "summaryOut", false), true)
			checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, input, true), languageBaselineEndpoint(t, nodes, "summaryOther", false), false)
		}
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "summarySeed", true), languageBaselineEndpoint(t, nodes, "summaryBefore", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "summaryFirst", true), languageBaselineEndpoint(t, nodes, "summaryBefore", false), false)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "summarySecond", true), languageBaselineEndpoint(t, nodes, "summaryBefore", false), false)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "summaryStressInput", true), languageBaselineEndpoint(t, nodes, "summaryStressOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "summaryLoopSeed", true), languageBaselineEndpoint(t, nodes, "summaryLoopOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "summaryLoopUpdate", true), languageBaselineEndpoint(t, nodes, "summaryLoopOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "summaryLoopUpdate", true), languageBaselineEndpoint(t, nodes, "summaryLoopRead", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "summaryLoopUpdate", true), languageBaselineEndpoint(t, nodes, "summaryLoopBefore", false), false)
		for _, pair := range [][2]string{{"freshLoopUpdate", "freshLoopRead"}, {"foreachLoopUpdate", "foreachLoopRead"}, {"doLoopUpdate", "doLoopRead"}} {
			checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, pair[0], true), languageBaselineEndpoint(t, nodes, pair[1], false), true)
		}
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "receiverLoopUpdate", true), languageBaselineEndpoint(t, nodes, "receiverLoopRead", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "receiverLoopUpdate", true), languageBaselineEndpoint(t, nodes, "receiverLoopBefore", false), false)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "aliasLoopUpdate", true), languageBaselineEndpoint(t, nodes, "aliasLoopRead", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "outputLoopInput", true), languageBaselineEndpoint(t, nodes, "outputLoopRead", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "outputLoopInput", true), languageBaselineEndpoint(t, nodes, "outputLoopBefore", false), false)
		for _, input := range []string{"captureEchoInput", "capturePrintInput"} {
			checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, input, true), languageBaselineEndpoint(t, nodes, "captureConstructsOut", false), true)
		}
		for _, pair := range [][2]string{{"captureContentsInput", "captureContentsOut"}, {"captureFlushInput", "captureFlushOut"}, {"captureNestedInput", "captureNestedOut"}} {
			checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, pair[0], true), languageBaselineEndpoint(t, nodes, pair[1], false), true)
		}
		crossSource := languageBaselineEndpoint(t, nodes, "captureCrossInput", false)
		checkHTTPLanguagePair(t, engine, crossSource, languageBaselineEndpoint(t, nodes, "captureCrossOut", false), true)
		checkHTTPLanguagePair(t, engine, crossSource, languageBaselineEndpoint(t, nodes, "captureCrossBefore", false), false)
		checkHTTPLanguagePair(t, engine, crossSource, languageBaselineEndpoint(t, nodes, "captureCrossOther", false), false)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "captureClosureInput", false), languageBaselineEndpoint(t, nodes, "captureClosureOut", false), true)
		topSource := languageBaselineEndpoint(t, nodes, "topLevelInput", false)
		checkHTTPLanguagePair(t, engine, topSource, languageBaselineEndpoint(t, nodes, "topLevelOut", false), true)
		checkHTTPLanguagePair(t, engine, topSource, languageBaselineEndpoint(t, nodes, "topLevelBefore", false), false)
		checkHTTPLanguagePair(t, engine, topSource, languageBaselineEndpoint(t, nodes, "topLevelOther", false), false)
		producerSource := languageBaselineEndpoint(t, nodes, "topProducerInput", false)
		checkHTTPLanguagePair(t, engine, producerSource, languageBaselineEndpoint(t, nodes, "topProducerOut", false), true)
		checkHTTPLanguagePair(t, engine, producerSource, languageBaselineEndpoint(t, nodes, "topLevelOut", false), false)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "topAnonInput", false), languageBaselineEndpoint(t, nodes, "topAnonOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "topCtorInput", false), languageBaselineEndpoint(t, nodes, "topCtorOut", false), true)
		staticSource := languageBaselineEndpoint(t, nodes, "topStaticInput", false)
		checkHTTPLanguagePair(t, engine, staticSource, languageBaselineEndpoint(t, nodes, "topStaticOut", false), true)
		checkHTTPLanguagePair(t, engine, staticSource, languageBaselineEndpoint(t, nodes, "topCtorOut", false), false)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "topInstanceInput", false), languageBaselineEndpoint(t, nodes, "topInstanceOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "topNullableInput", false), languageBaselineEndpoint(t, nodes, "topNullableOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "topDynamicInput", false), languageBaselineEndpoint(t, nodes, "topDynamicOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "topDynamicStaticInput", false), languageBaselineEndpoint(t, nodes, "topDynamicStaticOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "topDynamicFunctionInput", false), languageBaselineEndpoint(t, nodes, "topDynamicFunctionOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "crossFileInput", false), languageBaselineEndpoint(t, nodes, "crossFileOutput", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "crossFileInput", false), languageBaselineEndpoint(t, nodes, "crossWrappedOutput", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "crossFileInput", false), languageBaselineEndpoint(t, nodes, "crossNestedOutput", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "crossFileInput", false), languageBaselineEndpoint(t, nodes, "crossDynamicOutput", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "crossFileInput", false), languageBaselineEndpoint(t, nodes, "crossIndirectOutput", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "crossFileInput", false), languageBaselineEndpoint(t, nodes, "crossIndirectBefore", false), false)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "crossMethodInput", false), languageBaselineEndpoint(t, nodes, "crossMethodOutput", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "crossMethodInput", false), languageBaselineEndpoint(t, nodes, "crossDynamicMethodOutput", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "crossMethodInput", false), languageBaselineEndpoint(t, nodes, "crossDynamicInstanceOutput", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "crossMethodInput", false), languageBaselineEndpoint(t, nodes, "crossFileBefore", false), false)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "crossFileInput", false), languageBaselineEndpoint(t, nodes, "crossFileBefore", false), false)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "crossFileInput", false), languageBaselineEndpoint(t, nodes, "crossFileOther", false), false)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "crossLocalInput", false), languageBaselineEndpoint(t, nodes, "crossLocalOutput", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "crossLocalInput", false), languageBaselineEndpoint(t, nodes, "crossFileBefore", false), false)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "topCurlInput", false), languageBaselineEndpoint(t, nodes, "topCurlOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "phpReceiverInput", true), languageBaselineEndpoint(t, nodes, "phpReceiverOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "phpReceiverInput", true), languageBaselineEndpoint(t, nodes, "phpReceiverBefore", false), false)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "curlCallbackInput", true), languageBaselineEndpoint(t, nodes, "curlCallbackChunk", true), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "curlCallbackInput", true), languageBaselineEndpoint(t, nodes, "curlCallbackOut", false), true)
	}
	if fixture.language == "c" || fixture.language == "cpp" {
		checkNativeUnknownWritableGap(t, nodes, engine)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "indirectCrossInput", true), languageBaselineEndpoint(t, nodes, "indirectCrossOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "indirectCrossInput", true), languageBaselineEndpoint(t, nodes, "indirectCrossBefore", false), false)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "indirectCrossInput", true), languageBaselineEndpoint(t, nodes, "indirectCrossOther", false), false)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "unknownNativeInput", true), languageBaselineEndpoint(t, nodes, "unknownNativeIndirectOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "unknownNativeInput", true), languageBaselineEndpoint(t, nodes, "unknownNativeIndirectBefore", false), false)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "unknownNativeInput", true), languageBaselineEndpoint(t, nodes, "unknownNativeIndirectOther", false), false)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "offsetNativeInput", true), languageBaselineEndpoint(t, nodes, "offsetNativeOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "offsetNativeInput", true), languageBaselineEndpoint(t, nodes, "offsetNativeBefore", false), false)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "offsetNativeInput", true), languageBaselineEndpoint(t, nodes, "offsetNativeOther", false), false)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "easyUserInput", true), languageBaselineEndpoint(t, nodes, "easyUserOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "easyUninitInput", true), languageBaselineEndpoint(t, nodes, "easyUninitOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "easyStructInput", true), languageBaselineEndpoint(t, nodes, "easyStructOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "easyChoiceInput", true), languageBaselineEndpoint(t, nodes, "easyChoiceFirst", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "easyChoiceInput", true), languageBaselineEndpoint(t, nodes, "easyChoiceSecond", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "easyChoiceInput", true), languageBaselineEndpoint(t, nodes, "easyChoiceOther", false), false)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "easyReuseFirstInput", true), languageBaselineEndpoint(t, nodes, "easyReuseFirstOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "easyReuseSecondInput", true), languageBaselineEndpoint(t, nodes, "easyReuseSecondOut", false), true)
		checkHTTPNoVerifiedPath(t, engine, languageBaselineEndpoint(t, nodes, "easyReuseSecondInput", true), languageBaselineEndpoint(t, nodes, "easyReuseFirstOut", false))
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "easySeparateFirstInput", true), languageBaselineEndpoint(t, nodes, "easySeparateFirstOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "easySeparateSecondInput", true), languageBaselineEndpoint(t, nodes, "easySeparateSecondOut", false), true)
		checkHTTPNoVerifiedPath(t, engine, languageBaselineEndpoint(t, nodes, "easySeparateFirstInput", true), languageBaselineEndpoint(t, nodes, "easySeparateSecondOut", false))
		checkHTTPNoVerifiedPath(t, engine, languageBaselineEndpoint(t, nodes, "easySeparateSecondInput", true), languageBaselineEndpoint(t, nodes, "easySeparateFirstOut", false))
		// An opaque mutation may reach another field only as an explicitly uncertain path.
		checkHTTPNoVerifiedPath(t, engine, languageBaselineEndpoint(t, nodes, "easyStructInput", true), languageBaselineEndpoint(t, nodes, "easyStructOther", false))
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "easyUserInput", true), languageBaselineEndpoint(t, nodes, "easyUserBefore", false), false)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "easyUserInput", true), languageBaselineEndpoint(t, nodes, "easyUserOther", false), false)
	}
	if fixture.language == "csharp" {
		checkHTTPModeledFieldToBuffer(t, store, engine, languageBaselineEndpoint(t, nodes, "defaultBufferOut", false), "csharp.httpclient.fields")
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "paramReadInput", true), languageBaselineEndpoint(t, nodes, "paramReadOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "paramReadInput", true), languageBaselineEndpoint(t, nodes, "paramReadAliased", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "partialReadInput", true), languageBaselineEndpoint(t, nodes, "partialReadOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "partialReadInput", true), languageBaselineEndpoint(t, nodes, "partialReadAfter", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "partialReadInput", true), languageBaselineEndpoint(t, nodes, "partialReadBefore", false), false)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "partialReadInput", true), languageBaselineEndpoint(t, nodes, "partialReadOther", false), false)
		checkHTTPConsumerModels(t, store, "csharp.httpclient.content", []string{"ReadAsStringAsync", "ReadAsByteArrayAsync", "ReadAsStreamAsync"})
		checkHTTPConsumerResult(t, store, "csharp.httpclient.content", languageBaselineEndpoint(t, nodes, "httpClientOut", false))
		for _, prefix := range []string{"byte", "stream"} {
			checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, prefix+"Input", true), languageBaselineEndpoint(t, nodes, prefix+"Out", false), true)
		}
		checkHTTPPartialFieldModel(t, store, "csharp.httpclient.fields", "Content")
		checkHTTPPartialFieldModel(t, store, "csharp.restsharp.fields", "Content")
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "clientIsolatedInput", true), languageBaselineEndpoint(t, nodes, "clientIsolatedOut", false), false)
		// Unproven receiver state retains history as a candidate, never as verified content.
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "responseIsolatedInput", true), languageBaselineEndpoint(t, nodes, "responseIsolatedOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "optionInput", true), languageBaselineEndpoint(t, nodes, "optionOut", false), true)
	}
	if fixture.language == "cpp" {
		checkHTTPPartialFieldModel(t, store, "cpp.cpr.fields", "text")
		checkHTTPPartialFieldModel(t, store, "cpp.cpr.session-fields", "text")
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "cprSessionInput", true), languageBaselineEndpoint(t, nodes, "cprSessionOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "cprAsyncInput", true), languageBaselineEndpoint(t, nodes, "cprAsyncOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "cprOptionInput", true), languageBaselineEndpoint(t, nodes, "cprOptionOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "cprIsolatedInput", true), languageBaselineEndpoint(t, nodes, "cprIsolatedOut", false), false)
	}
	if fixture.language == "kotlin" {
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "kotlinBufferInput", true), languageBaselineEndpoint(t, nodes, "kotlinBufferOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "kotlinBufferInput", true), languageBaselineEndpoint(t, nodes, "kotlinBufferAliased", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "kotlinBufferInput", true), languageBaselineEndpoint(t, nodes, "kotlinBufferBefore", false), false)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "kotlinLocalInput", true), languageBaselineEndpoint(t, nodes, "kotlinLocalOut", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "kotlinLocalInput", true), languageBaselineEndpoint(t, nodes, "kotlinLocalAfter", false), true)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "kotlinLocalInput", true), languageBaselineEndpoint(t, nodes, "kotlinLocalBefore", false), false)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "kotlinLocalInput", true), languageBaselineEndpoint(t, nodes, "kotlinLocalOther", false), false)
		checkHTTPConsumerResult(t, store, "kotlin.ktor.content", languageBaselineEndpoint(t, nodes, "ktorOut", false))
		aliasOut := languageBaselineEndpoint(t, nodes, "ktorAliasOut", false)
		checkHTTPConsumerResult(t, store, "kotlin.ktor.content", aliasOut)
		checkHTTPProofPair(t, engine, languageBaselineEndpoint(t, nodes, "ktorAliasInput", true), aliasOut, httpPairExpectation{reachable: false})
		for _, prefix := range []string{"ktorCustom", "ktorClosed", "ktorPlugin"} {
			target := languageBaselineEndpoint(t, nodes, prefix+"Out", false)
			checkHTTPUnmodeledResult(t, store, target)
			checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, prefix+"Input", true), target, true)
		}
		checkHTTPPartialFieldModel(t, store, "kotlin.okhttp.fields", "body")
		checkHTTPConsumerResult(t, store, "kotlin.okhttp.content", languageBaselineEndpoint(t, nodes, "okhttpOut", false))
		bytes := languageBaselineEndpoint(t, nodes, "okhttpBytesOut", false)
		checkHTTPConsumerResult(t, store, "kotlin.okhttp.content", bytes)
		checkHTTPExactClient(t, store, engine, bytes, "kotlin.okhttp.content")
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "okhttpBytesInput", true), bytes, false)
		stream := languageBaselineEndpoint(t, nodes, "okhttpStreamOut", false)
		checkHTTPConsumerResult(t, store, "kotlin.inputstream.content", stream)
		checkHTTPExactClient(t, store, engine, stream, "kotlin.okhttp.stream")
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "okhttpStreamInput", true), stream, false)
		buffer := languageBaselineEndpoint(t, nodes, "okhttpStreamBufferOut", false)
		checkHTTPStreamExternalSource(t, store, engine, buffer, "kotlin.okhttp.stream")
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "okhttpStreamBufferInput", true), buffer, false)
		for _, prefix := range []string{"okhttpCustom", "okhttpArbitrary", "okhttpClosed", "okhttpUnknownStream"} {
			target := languageBaselineEndpoint(t, nodes, prefix+"Out", false)
			checkHTTPUnmodeledResult(t, store, target)
			checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, prefix+"Input", true), target, true)
		}
		for _, prefix := range []string{"okhttpStreamClosed", "okhttpBodyClosed"} {
			target := languageBaselineEndpoint(t, nodes, prefix+"Out", false)
			checkHTTPUnmodeledResult(t, store, target)
			checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, prefix+"Source", false), target, true)
		}
		partial := languageBaselineEndpoint(t, nodes, "okhttpPartialOut", false)
		checkHTTPUnmodeledResult(t, store, partial)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "okhttpPartialSource", false), partial, true)
		checkHTTPCatalogMethods(t, store, []httpCatalogMethod{
			{packagePath: "okhttp3", receiver: "OkHttpClient", name: "OkHttpClient"},
			{packagePath: "okhttp3", receiver: "OkHttpClient", name: "newCall"},
			{packagePath: "okhttp3", receiver: "Call", name: "execute"},
			{packagePath: "okhttp3", receiver: "ResponseBody", name: "string"},
			{packagePath: "io.ktor.client", receiver: "HttpClient", name: "HttpClient"},
			{packagePath: "io.ktor.client.request", receiver: "HttpClient", name: "get"},
			{packagePath: "io.ktor.client.statement", receiver: "HttpResponse", name: "bodyAsText"},
		})
	}
	if fixture.language == "java" {
		checkHTTPJavaVariants(t, store, engine, nodes)
		checkHTTPConsumerResult(t, store, "java.okhttp.content", languageBaselineEndpoint(t, nodes, "okhttpOut", false))
		checkHTTPConsumerResult(t, store, "java.apache.content", languageBaselineEndpoint(t, nodes, "apacheOut", false))
		checkHTTPUnmodeledResult(t, store, languageBaselineEndpoint(t, nodes, "closedParentOut", false))
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "closedParentSource", false), languageBaselineEndpoint(t, nodes, "closedParentOut", false), true)
		for _, prefix := range []string{"string", "bytes", "stream", "async"} {
			target := languageBaselineEndpoint(t, nodes, prefix+"Out", false)
			checkHTTPConsumerResult(t, store, "java.httpresponse.body", target)
			checkHTTPExactClient(t, store, engine, target, "java.httpresponse.body")
			checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, prefix+"Input", true), target, false)
		}
		for _, prefix := range []string{"localReplace", "custom", "clientReassigned", "handler", "reassigned", "canceled", "completed", "asyncReplace"} {
			target := languageBaselineEndpoint(t, nodes, prefix+"Out", false)
			checkHTTPUnmodeledResult(t, store, target)
			checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, prefix+"Input", true), target, true)
		}
		for _, prefix := range []string{"streamRead", "asyncStream"} {
			target := languageBaselineEndpoint(t, nodes, prefix+"Out", false)
			checkHTTPConsumerResult(t, store, "java.httpstream.readall", target)
			checkHTTPExactClient(t, store, engine, target, "java.httpresponse.body")
			checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, prefix+"Input", true), target, false)
		}
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "replacementInput", true), languageBaselineEndpoint(t, nodes, "completedOut", false), true)
		checkHTTPUnmodeledResult(t, store, languageBaselineEndpoint(t, nodes, "unknownStreamOut", false))
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "unknownStreamInput", true), languageBaselineEndpoint(t, nodes, "unknownStreamOut", false), true)
		checkHTTPUnmodeledResult(t, store, languageBaselineEndpoint(t, nodes, "closedOut", false))
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "closedSource", false), languageBaselineEndpoint(t, nodes, "closedOut", false), true)
		checkHTTPCatalogMethods(t, store, []httpCatalogMethod{
			{packagePath: "java.net.http", receiver: "HttpClient", name: "newHttpClient"},
			{packagePath: "java.net.http", receiver: "HttpClient", name: "send"},
			{packagePath: "java.net.http", receiver: "HttpResponse", name: "body"},
			{packagePath: "java.net.http", receiver: "HttpRequest", name: "newBuilder"},
			{packagePath: "java.net.http.HttpRequest", receiver: "Builder", name: "build"},
			{packagePath: "java.net.http.HttpResponse", receiver: "BodyHandlers", name: "ofString"},
			{packagePath: "java.net.http.HttpResponse", receiver: "BodyHandlers", name: "ofByteArray"},
			{packagePath: "java.net.http.HttpResponse", receiver: "BodyHandlers", name: "ofInputStream"},
			{packagePath: "java.net.http.HttpResponse", receiver: "BodyHandlers", name: "replacing"},
			{packagePath: "java.net.http.HttpResponse", receiver: "BodyHandlers", name: "discarding"},
			{packagePath: "java.net.http", receiver: "HttpClient", name: "sendAsync"},
		})
		for _, prefix := range []string{"replace", "discard"} {
			checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, prefix+"Input", true), languageBaselineEndpoint(t, nodes, prefix+"Out", false), true)
		}
	}
}

// checkPHPOptionBooleanEvidence validates literal syntax survives materialization and storage.
func checkPHPOptionBooleanEvidence(t *testing.T, edges []*basetypes.Edge, nodes map[string]*basetypes.Node) {
	t.Helper()
	want := map[int]bool{14: true, 16: false, 20: true}
	seen := map[int]bool{}
	for _, edge := range edges {
		if edge.Kind != basetypes.EdgeCalls || httpEdgeTargetIdentity(nodes, edge).SymbolName() != "curl_setopt" {
			continue
		}
		expected, ok := want[edge.Line]
		if !ok {
			continue
		}
		value, known := basetypes.CallArgumentBoolean(edge.Meta, 3)
		require.True(t, known, "line %d", edge.Line)
		require.Equal(t, expected, value, "line %d", edge.Line)
		symbol, known := basetypes.CallArgumentSymbol(edge.Meta, 2)
		require.True(t, known, "line %d", edge.Line)
		require.Equal(t, "CURLOPT_RETURNTRANSFER", symbol, "line %d", edge.Line)
		state, known := basetypes.CallArgumentSymbolLexicalState(edge.Meta, 2)
		require.True(t, known, "line %d", edge.Line)
		require.Equal(t, basetypes.LexicalAbsent, state, "line %d", edge.Line)
		seen[edge.Line] = true
	}
	require.Len(t, seen, len(want))
}

// checkPHPOptionContentModeEvidence validates explicit cURL handle-state facts survive storage.
func checkPHPOptionContentModeEvidence(t *testing.T, edges []*basetypes.Edge, nodes map[string]*basetypes.Node) {
	t.Helper()
	want := map[int]string{15: basetypes.CallContentModeReturn, 18: basetypes.CallContentModeOutput, 21: basetypes.CallContentModeReturn, 352: basetypes.CallContentModeReturn, 361: basetypes.CallContentModeOutput, 370: basetypes.CallContentModeReturn, 379: basetypes.CallContentModeOutput}
	seen := map[int]bool{}
	for _, edge := range edges {
		if edge.Kind != basetypes.EdgeCalls || httpEdgeTargetIdentity(nodes, edge).SymbolName() != "curl_exec" {
			continue
		}
		expected, ok := want[edge.Line]
		if !ok {
			continue
		}
		mode, known := edge.Meta[basetypes.MetaCallContentMode].(string)
		require.True(t, known, "line %d", edge.Line)
		require.Equal(t, expected, mode, "line %d", edge.Line)
		seen[edge.Line] = true
	}
	require.Len(t, seen, len(want))
}

// checkHTTPLanguagePair requires bounded, diagnosed candidates in both directions.
func checkHTTPLanguagePair(t *testing.T, engine *traverse.Engine, source, target *basetypes.Node, reachable bool) {
	checkHTTPProofPair(t, engine, source, target, httpPairExpectation{reachable: reachable, proof: basetypes.ValueProofCandidate})
}

type httpPairExpectation struct {
	reachable   bool
	proof       string
	anyVerified bool
}

// checkHTTPProofPair checks both query directions with an explicit content proof contract.
func checkHTTPProofPair(t *testing.T, engine *traverse.Engine, source, target *basetypes.Node, expected httpPairExpectation) {
	for _, direction := range []querypolicy.Direction{querypolicy.DirectionForward, querypolicy.DirectionReverse} {
		request := graphquery.QueryRequest{Starts: []string{source.ID}, Targets: []string{target.ID}, Direction: direction,
			Policy: querypolicy.Policy{Profile: basetypes.FlowTaint, IncludePotentialCandidates: true, Scope: querypolicy.GraphScope{WorkspaceID: source.WorkspaceID, RepoPrefix: source.RepoPrefix, ProjectID: source.ProjectID, ScopeID: source.ScopeID}}}
		if direction == querypolicy.DirectionReverse {
			request.Starts, request.Targets = request.Targets, request.Starts
		}
		result, err := engine.QueryContext(t.Context(), request)
		require.NoError(t, err)
		logHTTPPairObservation(t, httpPairEndpoints{source: source, target: target, direction: direction}, expected, result)
		assert.Equal(t, expected.reachable, len(result.Paths) > 0, "%s/%s", source.Name, direction)
		assert.False(t, result.Truncated)
		if expected.reachable && expected.proof == basetypes.ValueProofCandidate {
			checkHTTPStateGaps(t, result.Gaps)
		}
		if source.Name == "crossFileInput" && (target.Name == "crossWrappedOutput" || target.Name == "crossNestedOutput") {
			wrapped := false
			var outputs []string
			for _, path := range result.Paths {
				inner, outer := false, false
				for _, id := range path.Nodes {
					node, err := graph_store.ReadNodeStrict(t.Context(), engine.View().ContextReader(), id)
					require.NoError(t, err)
					if node == nil {
						continue
					}
					inner = inner || node.Name == "$php_possible_output" && strings.HasSuffix(node.FilePath, "cross_wrapper.php")
					outer = outer || node.Name == "$php_possible_output" && strings.HasSuffix(node.FilePath, "cross_wrapper_outer.php")
					if node.Meta[basetypes.MetaPossibleOutputPort] == true {
						outputs = append(outputs, node.Name+"@"+node.FilePath)
					}
				}
				wrapped = wrapped || inner && (target.Name != "crossNestedOutput" || outer)
			}
			require.True(t, wrapped, "one path must pass through the required wrapper output ports: %v", outputs)
		}
		if source.Name == "crossMethodInput" && (target.Name == "crossMethodOutput" || target.Name == "crossDynamicMethodOutput" || target.Name == "crossDynamicInstanceOutput") {
			port := false
			for _, path := range result.Paths {
				for _, id := range path.Nodes {
					node, err := graph_store.ReadNodeStrict(t.Context(), engine.View().ContextReader(), id)
					require.NoError(t, err)
					if node == nil {
						continue
					}
					port = port || node.Name == "$php_possible_output" && strings.HasSuffix(node.FilePath, "cross_producer.php")
				}
			}
			require.True(t, port, "one path must pass through the cross-file method output port")
		}
		if source.Name == "topCurlInput" {
			lines := map[int]bool{}
			for _, gap := range result.Gaps {
				if gap.Code == basetypes.GapOpaqueValueFlow && gap.Diagnostic != nil && strings.HasSuffix(gap.Diagnostic.FilePath, "top_curl.php") && gap.Diagnostic.Message == "call argument-to-return propagation has no semantic evidence" {
					lines[gap.Diagnostic.Line] = true
				}
			}
			require.True(t, lines[4] && lines[6], "query-time opaque call gaps must keep their call-site locations: %v", lines)
		}
		for _, path := range result.Paths {
			require.Equal(t, expected.proof, path.ValueProof)
		}
	}
}
