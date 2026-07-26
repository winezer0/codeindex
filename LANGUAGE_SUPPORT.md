# Language support policy

## Verified languages

The production index pipeline currently verifies these languages end to end:

| Language | Status |
| --- | --- |
| C, C++, C# | Supported |
| Go, Java, JavaScript | Supported |
| Kotlin, PHP, Python | Supported |
| Rust, TypeScript | Supported |

Supported means the parser extractor is registered and the indexing fixture produces file, symbol, and relation graph data. The multi-language test suite also applies unresolved-target and weak-origin quality gates.

## Audit evidence matrix

The production Indexer is also tested with one hardcoded source-to-call fixture per
supported language. `Yes` means that evidence is emitted for the current minimal fixture;
`No` identifies an unavailable enhancement and does not by itself make the language
unsupported.

| Language | Symbols | Calls | `arg_of` | `value_flow` | `returns_to` | Explicit entrypoint |
| --- | --- | --- | --- | --- | --- | --- |
| C | Yes | Yes | Yes | No | Yes | Yes |
| C++ | Yes | Yes | Yes | No | No | Yes |
| C# | Yes | Yes | Yes | No | No | Yes |
| Go | Yes | Yes | Yes | Yes | No | Yes |
| Java | Yes | Yes | Yes | No | No | Yes |
| JavaScript | Yes | Yes | Yes | Yes | No | No |
| Kotlin | Yes | Yes | Yes | No | No | Yes |
| PHP | Yes | Yes | Yes | Yes | No | No |
| Python | Yes | Yes | Yes | Yes | No | No |
| Rust | Yes | Yes | Yes | No | No | Yes |
| TypeScript | Yes | Yes | Yes | Yes | No | No |

All verified languages therefore provide the minimum cross-procedure audit evidence:
function or method symbols, call edges, and argument-to-parameter binding. Consumers must
check the matrix before requiring intraprocedural value flow, return binding, or explicit
entrypoint evidence from a language.

## Deferred languages

Dart, Groovy, Ruby, and Scala are intentionally unsupported for the long term. Their fixture directories remain in the repository to make the boundary visible, but they are excluded from coverage statistics and must produce zero indexed files, nodes, and edges.

Tree-sitter grammar availability, SAST rules, or file-extension detection alone does not qualify a language as supported. In particular, Ruby grammar support does not provide a codeindex extractor.

## Admission criteria

A deferred language may be reconsidered only through an explicit roadmap decision. Enabling it requires all of the following in one change series:

1. Register a production extractor through the normal parser registry.
2. Emit file, type, function or method, import, and call graph data using `basetypes` constants and `ToNode` targets.
3. Add hardcoded parser unit tests and codeindex end-to-end fixture coverage.
4. Define unresolved, synthetic, and weak-origin quality budgets.
5. Update this document and the stable unsupported-language test set.

Until those criteria are met, partial registration and zero-node placeholder support are not accepted.
