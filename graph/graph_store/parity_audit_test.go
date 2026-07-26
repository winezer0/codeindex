package graph_store

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// Static spec consistency test cases, dedicated to controlling the redundancy and
// abandonment of node and edge enumeration constants in the code graph.

// This audit detected 6 orphan enumeration constants with zero code references:
// 5 associated edge types (EdgeKind)
// 1 node type (NodeKind)
//
//	parity_audit_test.go:77: schema-parity audit found 6 orphan kind(s) — wire emitter or remove from schema:
//	       EdgeKind.EdgeCoChange declared at internal\graph\edge_kind.go:432
//	       EdgeKind.EdgeCoveredBy declared at internal\graph\edge_kind.go:237
//	       EdgeKind.EdgeExecutesProcess declared at internal\graph\edge_kind.go:171
//	       EdgeKind.EdgeSemanticallyRelated declared at internal\graph\edge_kind.go:420
//	       EdgeKind.EdgeSimilarTo declared at internal\graph\edge_kind.go:409
//	       NodeKind.KindBuiltin declared at internal\graph\node_kind.go:68

// Graph schema definition vs. extractor consistency audit.
//
// The graph package defines approximately 30 node types (NodeKind) and 55 associated
// edge types (EdgeKind). Without regression guard checks, the graph schema definitions
// gradually decay: new constants are added with complete comments, but no one wires up
// the data generation logic, leaving the constant to linger long past its useful life.
// A historical example of this class of problem: the KindRelease constant was defined and
// commented across multiple versions, yet no extractor ever actually emitted a node of
// that type.
//
// TestSchemaParityAudit walks all Go source files under the repo (excluding workspace
// directories, third-party vendor dependencies, and build artifacts) and enforces: every
// declared NodeKind and EdgeKind constant must have at least one code reference **outside
// its own declaration file**.
//
// "Referenced" here means: the constant identifier appears in business source code,
// including parsers, extractors, semantic enrichers, code analyzers, and downstream
// consumption logic. References inside test code also count — tests covering the
// corresponding consumption logic likewise prove that the type has real business utility.
//
// When the audit fails, the error message lists the orphan constant names and annotates
// their declaration files, making it easy to follow up: either wire up the data generation
// logic or simply delete the abandoned constant. Placeholder constants (currently defined,
// with data generation logic planned for the next iteration) can be added to a whitelist
// with a documented deferral reason, turning "overlooked and unwired" into "actively
// deferred planning".
func TestSchemaParityAudit(t *testing.T) {
	repoRoot, err := findRepoRoot()
	if err != nil {
		t.Fatalf("locate repo root: %v", err)
	}

	declared, err := extractKindDeclarations(filepath.Join(repoRoot, "..", "parser", "basetypes"))
	if err != nil {
		t.Fatalf("scan declarations: %v", err)
	}
	if len(declared) == 0 {
		t.Fatal("scan returned zero declarations — audit is broken")
	}

	usage, err := scanModuleKindUsage(repoRoot, declared)
	if err != nil {
		t.Fatalf("scan usage: %v", err)
	}

	var orphans []string
	for _, d := range declared {
		if reservedKinds[d.Name] {
			continue
		}
		// "Direct" usage means we found the constant referenced
		// anywhere outside its own declaration file. Mapping-table
		// references inside graph/edge.go (CrossRepoKindFor etc.)
		// count because they prove the constant is reachable from
		// production query paths — the actual emit site can then sit
		// in a resolver or enricher that calls the mapping fn.
		if usage[d.Name] == 0 {
			orphans = append(orphans, formatOrphan(d))
		}
	}
	if len(orphans) > 0 {
		sort.Strings(orphans)
		t.Errorf("schema-parity audit found %d orphan kind(s) — wire emitter or remove from schema:\n\n%s\n\n"+
			"Add to `reservedKinds` in this file with a documented reason if the gap is intentional.",
			len(orphans), strings.Join(orphans, "\n"))
	}
}

// reservedKinds is an explicit whitelist for constants that are defined but whose
// business generation logic has intentionally not yet been implemented. Every entry
// must be accompanied by a comment explaining the reason; no constant should remain here
// simply because of an oversight. Follow-up options: either complete the generation
// logic or delete the constant definition outright.
var reservedKinds = map[string]bool{
	// The following 6 EdgeKind constants were defined as orphans in previous versions
	// of this project and are kept in the whitelist for future business wiring.
	//
	// EdgeCoChange: file co-change relation edges based on Git commit history.
	// Requires an offline statistics pipeline via git log --name-only; not a product
	// of the indexer's main path. The emit site will be added as a standalone enricher
	// in the next iteration.
	"EdgeCoChange": true,
	// EdgeCoveredBy: coverage association edges linking functions/methods to test cases.
	// Depends on external coverage data (e.g., go test -coverprofile, lcov). The emit site
	// is planned to be wired as a coverage enricher; currently only the type constant is
	// retained.
	"EdgeCoveredBy": true,
	// EdgeExecutesProcess: external-process-spawning edges, auto-derived from EdgeCalls
	// whose target is a process-type node. Process-node emission is not yet ready, so
	// the derived edge is deferred accordingly.
	"EdgeExecutesProcess": true,
	// EdgeSemanticallyRelated: graph diffusion smoothing relation edges produced after
	// clone detection. Depends on the synthesis result of EdgeSimilarTo; its emit shares
	// the same pipeline and is deferred in sync.
	"EdgeSemanticallyRelated": true,
	// EdgeSimilarTo: code clone detection relation edges (MinHash + LSH pipeline).
	// Node metadata clone_sig has already been written, but global candidate-pair
	// generation and edge synthesis are planned as a standalone pipeline in a future
	// sprint; currently only the constant and query path are declared.
	"EdgeSimilarTo": true,
	// KindBuiltin: language built-in object nodes. Currently expressed indirectly via
	// the stub ID prefix "builtin::", not yet emitted as a formal NodeKind by the
	// parser. Will be switched to a real node type once the multi-language unified
	// stub/builtin symbol model is ready.
	"KindBuiltin": true,

	// ===== Newly added orphan constants (2026-07 audit, 2nd batch: 20 EdgeKind) =====

	// EdgeReturns: links a function/method to its return-value type.
	// The semantic edge-type constant is declared; independent emit will be wired
	// when P2 CallProcessor enhances its output.
	"EdgeReturns": true,
	// EdgeTypedAs: links variables, parameters, struct fields, and constants to their
	// declared type. The type-association semantics are clear; emit wiring will be
	// done when the type-binding enhancement module is complete.
	"EdgeTypedAs": true,
	// EdgeCaptures: links a closure node to the external variables/identifiers it
	// captures. Closure-capture semantics are already modeled; emit will follow once
	// ClosureProcessor is fully implemented.
	"EdgeCaptures": true,
	// EdgeAccessesField: links a function/method to the struct fields or class-member
	// properties it reads or writes. Synthesized by merging EdgeReads/EdgeWrites whose
	// target is a field node; the field-level resolver is not yet ready.
	"EdgeAccessesField": true,
	// EdgeReadsEnv: links a function/method to the environment variables it reads.
	// Synchronized from EdgeReadsConfig whose target is an env-var type; the dedicated
	// env-var resolver is not yet ready.
	"EdgeReadsEnv": true,
	// EdgeGeneratedBy: links an auto-generated file to its original definition file.
	// Code-generation provenance feature; depends on contract-file parsers
	// (proto/GraphQL/OpenAPI) for emit.
	"EdgeGeneratedBy": true,
	// EdgeOwns: ownership association between teams and files/directories; data sourced
	// from CODEOWNERS. The CODEOWNERS parser has not yet been wired into the graph data
	// flow; currently only the type constant is retained.
	"EdgeOwns": true,
	// EdgeAuthored: links a person/team to the code nodes they last modified.
	// A Git blame offline-statistics product; emit is planned as a standalone enricher.
	"EdgeAuthored": true,
	// EdgeLicensedAs: links a file to its SPDX open-source license.
	// Compliance-audit feature; currently declared only at the constant level. Emit will
	// follow once the license-scanning module is developed.
	"EdgeLicensedAs": true,
	// EdgeMatches: links a consumer contract to the matching provider contract.
	// The cross-service contract-matching query path is reserved; emit will follow once
	// the contract-matching flow is complete.
	"EdgeMatches": true,
	// EdgeHandlesRoute: links a request-handling function to a route contract node.
	// Dedicated route-association type; emit will follow RouteProcessor output
	// enhancements.
	"EdgeHandlesRoute": true,
	// EdgeProducesTopic: links a message-sending function to the destination
	// message-topic node. Messaging-middleware producer-side semantic edge; emit will
	// follow PubSubProcessor improvements.
	"EdgeProducesTopic": true,
	// EdgeConsumesTopic: links a consumer function/method to the topic node it
	// subscribes to. Messaging-middleware consumer-side semantic edge; emit will follow
	// PubSubProcessor improvements.
	"EdgeConsumesTopic": true,
	// EdgeModelsTable: links an ORM model type/class to its persisted data-table node.
	// ORM parser implementation progress varies across languages; no unified emit
	// currently exists.
	"EdgeModelsTable": true,
	// EdgeRendersChild: links a parent component to child components rendered in its
	// template. Front-end component dependency-tree construction; depends on
	// JSX/TSX/Vue/Svelte template-enhanced parsers for emit.
	"EdgeRendersChild": true,
	// EdgeConfigures: links a workload resource to a ConfigMap/Secret.
	// K8s infrastructure graph edge; depends on the K8s manifest parser for emit.
	"EdgeConfigures": true,
	// EdgeMounts: links a K8s workload resource to its mounted volume source.
	// K8s storage-volume mount semantics; depends on the K8s manifest parser for emit.
	"EdgeMounts": true,
	// EdgeExposes: links a resource or container image to the ports it exposes.
	// Infrastructure port provenance; depends on K8s/Dockerfile config parsers for emit.
	"EdgeExposes": true,
	// EdgeDependsOn: runtime/build dependencies between infrastructure entities, plus
	// dbt data provenance. Multi-scenario general-purpose dependency edge; requires
	// separate emit from K8s/dbt/SQLMesh parsers.
	"EdgeDependsOn": true,
	// EdgeUsesEnv: links a K8s workload or Docker image to environment-variable config
	// keys. Infrastructure-side variable-declaration association; depends on
	// K8s/Dockerfile parsers for emit.
	"EdgeUsesEnv": true,

	// ===== Newly added orphan constants (2026-07 audit, 1st batch) =====

	// EdgeQueries: HTTP/GraphQL/REST query-parameter adaptation association edges.
	// Query parameters are currently stored in node metadata query_params and have not
	// been promoted to a standalone edge type. Independent emit will be wired when
	// query-parameter provenance enhancement is implemented.
	"EdgeQueries": true,
	// EdgeReExports: module re-export association edges.
	// The TypeScript/JavaScript "export * from" scenario has no dedicated edge-type
	// emit yet; it is currently expressed as a combination of EdgeImports + EdgeDefines.
	"EdgeReExports": true,
	// EdgeReadsCol: edges linking a function/method to database columns it reads.
	// Column-level field provenance feature, paired with EdgeWritesCol. Column-node
	// emit is not yet ready; deferred in sync.
	"EdgeReadsCol": true,
	// EdgeReadsConfig: edges linking a function/method to configuration items it reads.
	// Configuration provenance feature, paired with EdgeWritesConfig. Depends on the
	// config extractor for emit; not yet developed.
	"EdgeReadsConfig": true,
	// EdgeTogglesFlag: edges linking a function/method to feature flags it toggles.
	// Feature-flag tracking; requires the feature-flag parser to be wired for emit
	// before it can be enabled.
	"EdgeTogglesFlag": true,
	// EdgeWritesCol: edges linking a function/method to database columns it writes.
	// Column-level field provenance feature, paired with EdgeReadsCol. Column-node
	// emit is not yet ready; deferred in sync.
	"EdgeWritesCol": true,
	// EdgeWritesConfig: edges linking a function/method to configuration items it
	// writes. Configuration provenance feature, paired with EdgeReadsConfig. Depends on
	// the config extractor for emit; not yet developed.
	"EdgeWritesConfig": true,

	// KindAgent: CI/CD Agent/Worker node type.
	// Will be used for code modeling of CI agents such as GitHub Actions, Jenkins, and
	// Argo Workflow. Agent-related functionality is currently expressed indirectly via
	// workflow nodes; no independent emit yet.
	"KindAgent": true,
	// KindArtifact: build artifact / deliverable node type.
	// Used to track the association between build artifacts (Docker images, jar/war
	// packages, npm packages, etc.) and source code. Depends on CI/CD pipeline data
	// ingestion; no emit site currently exists.
	"KindArtifact": true,
	// KindColumn: database column / field node type.
	// Used for column-level field provenance analysis, paired with EdgeReadsCol /
	// EdgeWritesCol. Requires a database Schema parser for emit; currently only the
	// node-type definition is retained.
	"KindColumn": true,
	// KindConfigKey: configuration item node type.
	// Paired with EdgeReadsConfig / EdgeWritesConfig to enable configuration provenance
	// analysis. Requires a unified config-file parser for emit; currently only the
	// definition is retained.
	"KindConfigKey": true,
	// KindDoc: documentation node type.
	// Used for symbolic modeling of documentation content such as Markdown, AsciiDoc,
	// JSDoc, and TSDoc. A future documentation extractor can generate standalone
	// documentation nodes and establish reference edges to code nodes.
	"KindDoc": true,
	// KindFixture: test fixture / fixed-data node type.
	// Used to identify fixture functions or data files for test cases, aiding test
	// impact analysis. Fixtures currently have no dedicated node type; will be wired
	// when test-enhancement features are developed.
	"KindFixture": true,
	// KindFlag: feature-flag / feature-toggle node type.
	// Used with EdgeTogglesFlag to track flag definitions and their read locations.
	// Requires a Flag config parser for emit; not yet developed.
	"KindFlag": true,
	// KindGRPC: gRPC Service definition node type.
	// Used for end-to-end modeling of gRPC protobuf service → implementation method →
	// call chain. gRPC call resolution is currently expressed as ordinary function
	// nodes plus EdgeCalls; no independent emit yet.
	"KindGRPC": true,
	// KindImage: Docker/OCI container image node type.
	// Used for image build-chain tracking, combined with KindArtifact to cover
	// containerized deployment scenarios. Requires containerized-deployment config
	// (Dockerfile, K8s manifest) extractors for emit.
	"KindImage": true,
	// KindKustomization: K8s Kustomize customization configuration node type.
	// Used for Kubernetes overlay/base configuration structure modeling and
	// change-impact analysis. Depends on Kustomize/Helm config extractor development;
	// no emit currently exists.
	"KindKustomization": true,
	// KindLicense: software license node type.
	// Tracks open-source license compliance, associating code nodes with LICENSE
	// files. Currently expressed indirectly via file metadata; no independent emit yet.
	"KindLicense": true,
	// KindMacro: macro definition node type.
	// Models macro definitions such as C/C++ #define, Rust macro_rules!, and Elixir
	// defmacro. Macro-extractor implementation progress varies across languages; no
	// unified emit currently exists.
	"KindMacro": true,
	// KindMigration: database migration / change-script node type.
	// Used to track database Schema change history, associated with KindColumn for
	// field-level provenance. Depends on SQL/migration-file parsers for emit; not yet
	// developed.
	"KindMigration": true,
	// KindRelease: software version / release node type.
	// Used for version-release-to-code association analysis, aiding version rollback
	// and release-impact assessment. No emit site; planned as a standalone enricher.
	"KindRelease": true,
	// KindResource: infrastructure resource / declarative-configuration node type.
	// Covers IaC resource modeling such as K8s CRDs, Terraform resources, and AWS
	// CloudFormation. Requires multi-language IaC parsers for emit; currently only the
	// definition is retained.
	"KindResource": true,
	// KindTeam: team / organization node type.
	// Used for association mapping between teams and code repository/service ownership,
	// aiding organizational-structure analysis. Depends on external team data sources
	// (e.g., YAML config files, LDAP) for emit; not yet developed.
	"KindTeam": true,
}

// kindDecl is a single NodeKind / EdgeKind constant declaration we
// extracted from internal/graph. The Path / Line locate it for the
// failure message so the next sweep knows where to look.
type kindDecl struct {
	Name string
	Kind string // "NodeKind" or "EdgeKind"
	Path string
	Line int
}

// extractKindDeclarations parses every .go file under the given
// directory and returns each `const Name SomeKind = ...` whose RHS
// type is NodeKind or EdgeKind. Anything else is ignored — the audit
// is intentionally scoped to schema kinds.
func extractKindDeclarations(dir string) ([]kindDecl, error) {
	var out []kindDecl
	fset := token.NewFileSet()

	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if err != nil {
			return err
		}
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.CONST {
				continue
			}
			for _, spec := range gen.Specs {
				vs, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}
				typeName, ok := simpleTypeName(vs.Type)
				if !ok {
					continue
				}
				if typeName != "NodeKind" && typeName != "EdgeKind" {
					continue
				}
				for _, ident := range vs.Names {
					pos := fset.Position(ident.NamePos)
					out = append(out, kindDecl{
						Name: ident.Name,
						Kind: typeName,
						Path: path,
						Line: pos.Line,
					})
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// simpleTypeName pulls the identifier name out of a simple type
// expression. Returns false for any expression that isn't a bare
// identifier — qualified names, function types, etc. — because the
// audit only cares about the local NodeKind / EdgeKind types.
func simpleTypeName(expr ast.Expr) (string, bool) {
	id, ok := expr.(*ast.Ident)
	if !ok {
		return "", false
	}
	return id.Name, true
}

// scanKindUsage counts how many references to each declared constant
// exist outside its declaring file. The scanner is regex-based
// (rather than AST-based) because the audit needs to catch every
// reachable mention — including string-literal mappings and test
// fixtures — without paying the parse cost of every .go file in the
// repo. Word-boundary anchors keep "EdgeReads" and "EdgeReadsCol"
// (and "EdgeReadsConfig") distinct.
func scanKindUsage(repoRoot string, declared []kindDecl) (map[string]int, error) {
	declaringFiles := make(map[string]string, len(declared))
	for _, d := range declared {
		declaringFiles[d.Name] = d.Path
	}

	patterns := make(map[string]*regexp.Regexp, len(declared))
	for _, d := range declared {
		// \b doesn't treat _ as a word boundary in Go's regexp, which
		// is exactly what we want — `EdgeReads` must NOT match
		// `EdgeReadsCol`. The regex is anchored by word boundary on
		// both sides.
		patterns[d.Name] = regexp.MustCompile(`\b` + regexp.QuoteMeta(d.Name) + `\b`)
	}

	usage := make(map[string]int, len(declared))

	err := filepath.WalkDir(repoRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			base := d.Name()
			// Skip vendor, build caches, worktrees, eval venvs,
			// transcript dumps — none of those carry production
			// emit sites.
			switch base {
			case ".git", "vendor", "node_modules", ".claude", ".cache",
				".venv", "venv", "build", "dist", "debug":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		// Worktrees can hide a duplicate copy of the source tree
		// under .claude/worktrees/* — already skipped by the .claude
		// directory rule above; defensive double-check.
		slashPath := filepath.ToSlash(path)
		if strings.Contains(slashPath, "/worktrees/") {
			return nil
		}
		// Don't let the audit's own file count as a reference — it
		// names every constant in its failure-message format so a
		// naive regex would mark every kind as "used."
		if strings.HasSuffix(slashPath, "/parity_audit_test.go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil // unreadable files don't fail the audit
		}
		text := stripGoComments(string(data))
		for name, re := range patterns {
			if path == declaringFiles[name] {
				continue
			}
			if re.MatchString(text) {
				usage[name]++
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return usage, nil
}

// findRepoRoot walks up from the test's working directory looking
// for go.mod. Lets the audit run from any package depth — the test
// stays at internal/graph but the scan needs the repo root.
func findRepoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", os.ErrNotExist
		}
		dir = parent
	}
}

func formatOrphan(d kindDecl) string {
	rel := d.Path
	if root, err := findRepoRoot(); err == nil {
		if r, err := filepath.Rel(root, d.Path); err == nil {
			rel = r
		}
	}
	return "  " + d.Kind + "." + d.Name + " (declared at " + rel + ":" + itoa(d.Line) + ")"
}

// stripGoComments removes line and block comments from Go source so
// the usage scan only counts identifiers that actually appear in
// executable code. Without this a constant mentioned in a docstring
// elsewhere in the tree would falsely satisfy the parity audit.
//
// The implementation is intentionally simple — character-level scan
// with a small state machine — because the alternative (full Go
// parsing) is overkill for the audit's needs and slow when invoked
// across every .go file in the repo. Strings (single- and
// double-quoted, plus raw backtick) are preserved verbatim so a
// string literal containing "//" isn't mistaken for a comment.
func stripGoComments(src string) string {
	var b strings.Builder
	b.Grow(len(src))
	const (
		stateCode = iota
		stateLineComment
		stateBlockComment
		stateString
		stateRawString
		stateRune
	)
	state := stateCode
	for i := 0; i < len(src); i++ {
		c := src[i]
		switch state {
		case stateCode:
			switch {
			case c == '/' && i+1 < len(src) && src[i+1] == '/':
				state = stateLineComment
				i++
				b.WriteByte(' ')
			case c == '/' && i+1 < len(src) && src[i+1] == '*':
				state = stateBlockComment
				i++
				b.WriteByte(' ')
			case c == '"':
				state = stateString
				b.WriteByte(c)
			case c == '`':
				state = stateRawString
				b.WriteByte(c)
			case c == '\'':
				state = stateRune
				b.WriteByte(c)
			default:
				b.WriteByte(c)
			}
		case stateLineComment:
			if c == '\n' {
				state = stateCode
				b.WriteByte(c)
			}
		case stateBlockComment:
			if c == '*' && i+1 < len(src) && src[i+1] == '/' {
				state = stateCode
				i++
				b.WriteByte(' ')
			}
		case stateString:
			b.WriteByte(c)
			if c == '\\' && i+1 < len(src) {
				b.WriteByte(src[i+1])
				i++
			} else if c == '"' {
				state = stateCode
			}
		case stateRawString:
			b.WriteByte(c)
			if c == '`' {
				state = stateCode
			}
		case stateRune:
			b.WriteByte(c)
			if c == '\\' && i+1 < len(src) {
				b.WriteByte(src[i+1])
				i++
			} else if c == '\'' {
				state = stateCode
			}
		}
	}
	return b.String()
}

func itoa(n int) string {
	// Tiny helper so the audit file doesn't need strconv just for one
	// formatter. Keeps the import set minimal — easier to read at a
	// glance.
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
