import { describe, expect, it } from 'vitest'

import { enUS } from './en-US'
import { labelEdge, labelKind, labelOrigin, labelSeverity, messages, translate } from './index'
import { zhCN } from './zh-CN'

const supportedNodeKinds = [
  'file', 'package', 'function', 'method', 'type', 'interface', 'variable', 'import', 'contract',
  'field', 'constant', 'enum_member', 'macro', 'param', 'closure', 'local', 'generic_param', 'table', 'column',
  'migration', 'config_key', 'flag', 'module', 'resource', 'kustomization', 'image', 'event', 'string', 'fixture',
  'todo', 'team', 'release', 'license', 'artifact', 'doc', 'agent',
]
const supportedEdgeKinds = [
  'contains', 'defines', 'calls', 'instantiates', 'implements', 'extends', 'references',
  'member_of', 'provides', 'consumes', 'matches', 'annotated', 'tests', 'framework_entry', 'reads', 'writes',
  'throws', 'param_of', 'returns', 'typed_as', 'type_candidate', 'captures', 'spawns', 'sends', 'recvs', 'value_flow', 'arg_of',
  'returns_to', 'owns', 'authored', 'covered_by', 'aliases', 'composes', 'licensed_as', 'reads_config', 'writes_config',
  'reads_env', 'uses_env', 'toggles_flag', 'accesses_field', 'emits', 'listens_on', 'route_to_handler',
  'method_dispatch_to', 'renders_child', 'generated_by', 'queries', 'reads_col', 'writes_col', 'models_table',
  'configures', 'mounts', 'exposes', 'depends_on', 'depends_on_module', 'package_workspace_member',
]
const supportedOrigins = ['lsp_resolved', 'lsp_dispatch', 'ast_resolved', 'ast_inferred', 'text_matched', 'ast_inferred_fallback', 'speculative', 'unknown']

describe('i18n resources', () => {
  it('keeps Chinese and English message keys complete', () => {
    expect(Object.keys(enUS).sort()).toEqual(Object.keys(zhCN).sort())
  })

  it('interpolates values and labels graph vocabulary', () => {
    expect(translate('en-US', 'graphCount', { nodes: 2, edges: 3, limited: '' })).toBe('2 nodes / 3 edges')
    expect(translate('zh-CN', 'filesCount', { shown: 1, total: 2 })).toBe('1 / 2 个文件')
    expect(labelKind('en-US', 'function')).toBe('Function')
    expect(labelEdge('en-US', 'arg_of')).toBe('Argument of')
    expect(labelEdge('zh-CN', 'type_candidate')).toBe('类型候选')
    expect(labelOrigin('zh-CN', 'ast_resolved')).toBe('AST 已解析')
    expect(labelSeverity('zh-CN', 'critical')).toBe('严重')
  })

  it('translates every supported graph kind and origin', () => {
    for (const kind of supportedNodeKinds) {
      expect(labelKind('zh-CN', kind), kind).not.toBe(kind)
      expect(labelKind('en-US', kind), kind).not.toBe(kind)
    }
    for (const edge of supportedEdgeKinds) {
      expect(labelEdge('zh-CN', edge), edge).not.toBe(edge)
      expect(labelEdge('en-US', edge), edge).not.toBe(edge)
    }
    for (const origin of supportedOrigins) {
      expect(labelOrigin('zh-CN', origin), origin).not.toBe(origin)
      expect(labelOrigin('en-US', origin), origin).not.toBe(origin)
    }
  })

  it('exposes both locale resource sets', () => {
    expect(messages['zh-CN'].language).toBe('语言')
    expect(messages['en-US'].language).toBe('Language')
  })
})
