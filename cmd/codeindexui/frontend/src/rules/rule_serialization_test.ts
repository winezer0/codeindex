import { describe, expect, it } from 'vitest'

import { serializeRuleFile, toYaml } from './rule_serialization'

describe('rule serialization', () => {
  it('retains shared fixture references when exporting rules', () => {
    const current = { name: 'audit', description: 'audit', severity: 'medium', category: 'resource.exhaustion', match: 'call', confirmation_kind: 'data', test_cases: [{ name: 'shared', expect: 'match' as const, files: [{ path: 'operations.go', content: '', fixture: 'vulndemo/others/rule-audit-obligations/operations.go' }] }] }
    expect(JSON.parse(serializeRuleFile(current, 'json')).rules[0].test_cases[0].files[0].fixture).toBe(current.test_cases[0].files[0].fixture)
    expect(serializeRuleFile(current, 'yaml')).toContain('fixture: vulndemo/others/rule-audit-obligations/operations.go')
  })
  it('preserves description and explicit verification in exports', () => {
    const current = { name: 'release', description: 'Inspect release ownership', severity: 'medium', category: 'resource.exhaustion', match: 'call', confirmation_kind: 'resource' }
    expect(JSON.parse(serializeRuleFile(current, 'json')).rules[0]).toEqual(current)
    expect(serializeRuleFile(current, 'yaml')).toContain('confirmation_kind: resource')
    expect(serializeRuleFile(current, 'yaml')).not.toContain('verify:')
    expect(JSON.parse(serializeRuleFile(current, 'json')).rules[0]).not.toHaveProperty('verify')
  })
  it('renders a scanner-compatible YAML rule document', () => {
    expect(toYaml({ rules: [{ name: 'custom-command', match: 'direct', confirmation_kind: 'data', locate: 'CODE', sinks: ['exec\\.Command'] }] })).toBe([
      'rules:',
      '  -',
      '    name: custom-command',
      '    match: direct',
      '    confirmation_kind: data',
      '    locate: CODE',
      '    sinks:',
      '      - exec\\.Command',
    ].join('\n'))
  })

  it('renders suffixes as a YAML sequence', () => {
    expect(toYaml({ rules: [{ match: 'direct', confirmation_kind: 'data', locate: 'CODE', suffixes: ['.env', '.yaml'] }] })).toContain('suffixes:\n      - .env\n      - .yaml')
  })
  it('exports suffixes in YAML and JSON rule files', () => {
    const current = { name: 'config', description: 'test', severity: 'high', category: 'sensitive_data_leak', match: 'direct', confirmation_kind: 'data', locate: 'CODE', sinks: ['password'], suffixes: ['.env'] }
    expect(serializeRuleFile(current, 'yaml')).toContain('suffixes:\n      - .env')
    expect(JSON.parse(serializeRuleFile(current, 'json')).rules[0].suffixes).toEqual(['.env'])
  })

  it('serializes grouped source, sink and edge filters in YAML and JSON', () => {
    const current = {
      name: 'filtered-flow', description: 'test', severity: 'high', category: 'command_injection', match: 'call', confirmation_kind: 'data', locate: 'NODE',
      sources: ['app.Input'], sinks: ['os/exec.Command'],
      source_filters: { kinds: ['function'], packages: ['app/input'] },
      sink_filters: { kinds: ['function', 'method'], packages: ['os/exec'] },
      edge_filters: { kinds: ['calls'], origins: ['ast_resolved'] },
    }
    const yaml = serializeRuleFile(current, 'yaml')
    expect(yaml).toContain('source_filters:\n      kinds:\n        - function\n      packages:\n        - app/input')
    expect(yaml).toContain('sink_filters:\n      kinds:\n        - function\n        - method\n      packages:\n        - os/exec')
    expect(yaml).toContain('edge_filters:\n      kinds:\n        - calls\n      origins:\n        - ast_resolved')
    const json = JSON.parse(serializeRuleFile(current, 'json')).rules[0]
    expect(json.source_filters).toEqual(current.source_filters)
    expect(json.sink_filters).toEqual(current.sink_filters)
    expect(json.edge_filters).toEqual(current.edge_filters)
  })

  it('exports embedded multi-file rule test cases', () => {
    const current = {
      name: 'flow', description: 'test', severity: 'high', category: 'command_injection', match: 'call', confirmation_kind: 'data', locate: 'NODE',
      sources: ['source'], sinks: ['sink'], languages: ['go'],
      test_cases: [{ name: 'connected', expect: 'match' as const, files: [{ path: 'source.go', content: 'package main\nfunc source(){ sink() }' }, { path: 'sink.go', content: 'package main\nfunc sink() {}' }] }],
    }
    const yaml = serializeRuleFile(current, 'yaml')
    expect(yaml).toContain('test_cases:\n      -\n        name: connected\n        expect: match')
    expect(yaml).toContain('path: source.go')
    expect(JSON.parse(serializeRuleFile(current, 'json')).rules[0].test_cases).toEqual(current.test_cases)
  })

  it('exports stable ID without rule management metadata', () => {
    const rule = { id: 'stable-id', name: 'sample', description: 'sample', severity: 'high', category: 'test', match: 'direct', confirmation_kind: 'data', locate: 'CODE', sinks: ['secret'], origin: 'user' as const, overridden: true, revision: 'hash' }
    const exported = JSON.parse(serializeRuleFile(rule, 'json')).rules[0]
    expect(exported.id).toBe('stable-id')
    expect(exported.origin).toBeUndefined()
    expect(exported.revision).toBeUndefined()
    expect(exported.overridden).toBeUndefined()
  })
})
