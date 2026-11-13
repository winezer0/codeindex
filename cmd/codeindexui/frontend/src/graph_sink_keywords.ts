import type { GraphNode } from './features/graph/types'

// sinkKeywordsByLanguage groups editable sink keywords by source language.
export const sinkKeywordsByLanguage: Readonly<Record<string, readonly string[]>> = {
  common: ['eval', 'exec', 'system', 'popen', 'spawn'],
  go: ['os/exec', 'database/sql.query', 'http.client.do', 'template.execute'],
  java: ['runtime.exec', 'processbuilder', 'statement.execute', 'objectinputstream'],
  javascript: ['child_process.exec', 'child_process.spawn', 'innerhtml', 'dangerouslysetinnerhtml'],
  typescript: ['child_process.exec', 'child_process.spawn', 'innerhtml', 'dangerouslysetinnerhtml'],
  python: ['os.system', 'subprocess', 'pickle.loads', 'yaml.load', 'jinja2.template.render'],
  php: ['shell_exec', 'passthru', 'unserialize', 'file_get_contents', 'include', 'require'],
  cpp: ['system', 'popen', 'execve', 'strcpy', 'sprintf'],
  c: ['system', 'popen', 'execve', 'strcpy', 'sprintf'],
  rust: ['std::process::command', 'command::new', 'serde_json::from_str'],
}

const sinkKeywords = buildSinkKeywords()
type SinkKeywordNode = Pick<GraphNode, 'kind' | 'name' | 'qual_name' | 'package' | 'signature' | 'node_meta' | 'view_only'>

// normalizeSinkKeyword normalizes names so equivalent separators match.
export function normalizeSinkKeyword(value: string): string {
  return value.toLowerCase().replace(/[\s./\\:_$-]+/g, '')
}

// buildSinkKeywords merges all language groups into a stable normalized list.
function buildSinkKeywords(): string[] {
  return Array.from(new Set(Object.values(sinkKeywordsByLanguage).flat().map(normalizeSinkKeyword).filter(Boolean))).sort((left, right) => {
    if (left.length !== right.length) return right.length - left.length
    return left < right ? -1 : left > right ? 1 : 0
  })
}

// sinkKeywordList returns the deduplicated keyword list used by graph matching.
export function sinkKeywordList(): string[] {
  return [...sinkKeywords]
}

// matchedSinkKeyword returns the first matching keyword for function or method nodes.
export function matchedSinkKeyword(node: SinkKeywordNode): string | undefined {
  if (node.kind !== 'function' && node.kind !== 'method') return undefined
  const metadataPath = typeof node.node_meta?.import_path === 'string' ? node.node_meta.import_path : ''
  const text = normalizeSinkKeyword([node.name, node.qual_name, node.package, node.signature, metadataPath].filter(Boolean).join(' '))
  return sinkKeywords.find((keyword) => text.includes(keyword))
}

// graphNodeClassNames returns Cytoscape classes for graph node presentation.
export function graphNodeClassNames(node: SinkKeywordNode): string[] {
  return [node.view_only ? 'unresolved-boundary' : '', matchedSinkKeyword(node) ? 'potential-sink-node' : ''].filter(Boolean)
}
