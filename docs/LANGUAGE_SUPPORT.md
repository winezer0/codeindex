# Language support policy

## Verified languages

The production index pipeline currently verifies these languages end to end:

| Language             | Status    |
|----------------------|-----------|
| C, C++, C#           | Supported |
| Go, Java, JavaScript | Supported |
| Kotlin, PHP, Python  | Supported |
| Rust, TypeScript     | Supported |

Supported means the parser extractor is registered and the indexing fixture produces file, symbol, and relation graph
data. The multi-language test suite also applies unresolved-target and weak-origin quality gates.

## Audit evidence matrix

The production Indexer is tested with one hardcoded feature-isolated flow per supported
language: `source -> copied -> identity(parameter) -> result -> sink(parameter)`. Matrix
cells require the exact expected endpoint names, not merely the presence of an edge kind.

| Language   | Local assignment | Identity argument | Return to result | Sink argument | Invalid void return | Explicit entrypoint |
|------------|------------------|-------------------|------------------|---------------|---------------------|---------------------|
| C          | Yes              | Yes               | Yes              | Yes           | No                  | Yes                 |
| C++        | Yes              | Yes               | Yes              | Yes           | No                  | Yes                 |
| C#         | Yes              | Yes               | Yes              | Yes           | No                  | Yes                 |
| Go         | Yes              | Yes               | Yes              | Yes           | No                  | Yes                 |
| Java       | Yes              | Yes               | Yes              | Yes           | No                  | Yes                 |
| JavaScript | Yes              | Yes               | Yes              | Yes           | No                  | No                  |
| Kotlin     | Yes              | Yes               | Yes              | Yes           | No                  | Yes                 |
| PHP        | Yes              | Yes               | Yes              | Yes           | No                  | No                  |
| Python     | Yes              | Yes               | Yes              | Yes           | No                  | No                  |
| Rust       | Yes              | Yes               | Yes              | Yes           | No                  | Yes                 |
| TypeScript | Yes              | Yes               | Yes              | Yes           | No                  | No                  |

All verified languages emit function or method symbols, call edges, and the complete
endpoint-validated flow for this fixture. Java models its return-to-result relation as
`value_flow`; the other languages may use `returns_to`. Both edge kinds are traversable
data-flow evidence. Script languages rely on top-level execution instead of an explicit
entrypoint node.

Top-level execution roots are not currently inferred by codeindex. PHP emits a file-owned
top-level call for this fixture, while JavaScript, TypeScript, and Python do not. A uniform
execution-root contract is deferred until those parsers emit equivalent graph evidence;
codeindex does not mark every script file reachable or rescan source text to guess it.

The same matrix requires reversed local assignments, cross-call parameter bindings,
return bindings to an unrelated local, and return bindings from void functions to remain
absent for every verified language.

## Deferred languages

Dart, Groovy, Ruby, and Scala are intentionally unsupported for the long term. Their fixture directories remain in the
repository to make the boundary visible, but they are excluded from coverage statistics and must produce zero indexed
files, nodes, and edges.

Tree-sitter grammar availability, SAST rules, or file-extension detection alone does not qualify a language as
supported. In particular, Ruby grammar support does not provide a codeindex extractor.

## Admission criteria

A deferred language may be reconsidered only through an explicit roadmap decision. Enabling it requires all of the
following in one change series:

1. Register a production extractor through the normal parser registry.
2. Emit file, type, function or method, import, and call graph data using `basetypes` constants and `ToNode` targets.
3. Add hardcoded parser unit tests and codeindex end-to-end fixture coverage.
4. Define unresolved, synthetic, and weak-origin quality budgets.
5. Update this document and the stable unsupported-language test set.

Until those criteria are met, partial registration and zero-node placeholder support are not accepted.
