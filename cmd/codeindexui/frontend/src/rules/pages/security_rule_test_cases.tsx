import { useEffect, useState } from 'react'
import { ChevronDown } from 'lucide-react'

import { useI18n } from '../i18n'
import type { RuleTestCase } from '../features/audit/types'

// RuleTestCasesEditor edits embedded positive and negative rule fixtures.
export function RuleTestCasesEditor({ value, onChange }: { value: RuleTestCase[]; onChange: (value: RuleTestCase[]) => void }) {
  const { t } = useI18n()
  const [openCaseIndex, setOpenCaseIndex] = useState<number | null>(() => {
    const index = value.findIndex((testCase) => !testCase.name.trim() || testCase.files.length === 0 || testCase.files.some((file) => !file.path.trim()))
    return index < 0 ? null : index
  })
  useEffect(() => {
    const invalidIndex = value.findIndex((testCase) => !testCase.name.trim() || testCase.files.length === 0 || testCase.files.some((file) => !file.path.trim()))
    if (invalidIndex >= 0) setOpenCaseIndex((current) => current === null ? invalidIndex : current)
  }, [value])
  const updateCase = (index: number, next: RuleTestCase) => onChange(value.map((item, itemIndex) => itemIndex === index ? next : item))
  const addCase = () => { setOpenCaseIndex(value.length); onChange([...value, { name: `case-${value.length + 1}`, expect: 'match', files: [{ path: '', content: '' }] }]) }
  const removeCase = (index: number) => { setOpenCaseIndex((current) => current === null ? null : current === index ? null : current > index ? current - 1 : current); onChange(value.filter((_, itemIndex) => itemIndex !== index)) }
  return <section className="security-rule-test-cases">
    <div className="security-rule-test-heading"><h3>{t('ruleTestCases')}</h3><button type="button" onClick={addCase}>{t('addRuleTestCase')}</button></div>
    {value.map((testCase, caseIndex) => <fieldset key={caseIndex}>
      <div className="security-rule-test-heading"><button type="button" className="rule-test-case-toggle" aria-expanded={openCaseIndex === caseIndex} onClick={() => setOpenCaseIndex((current) => current === caseIndex ? null : caseIndex)}><ChevronDown size={15} className={openCaseIndex === caseIndex ? 'expanded' : ''} /><span>{testCase.name || `${t('ruleTestCases')} ${caseIndex + 1}`} · {testCase.expect} · {testCase.files.length}</span></button><button type="button" onClick={() => removeCase(caseIndex)}>{t('remove')}</button></div>
      {openCaseIndex === caseIndex && <div className="rule-test-case-body"><div className="security-rule-test-heading rule-test-case-meta">
        <input aria-label={t('ruleTestCaseName')} value={testCase.name} onChange={(event) => updateCase(caseIndex, { ...testCase, name: event.target.value })} />
        <select aria-label={t('ruleTestExpectation')} value={testCase.expect} onChange={(event) => updateCase(caseIndex, { ...testCase, expect: event.target.value as RuleTestCase['expect'] })}><option value="match">match</option><option value="no_match">no_match</option></select>
        <input aria-label={t('ruleTestLanguage')} placeholder={t('ruleTestLanguageHint')} value={testCase.language || ''} onChange={(event) => updateCase(caseIndex, { ...testCase, language: event.target.value })} />
      </div>
      {testCase.files.map((file, fileIndex) => <div className="security-rule-test-file" key={fileIndex}>
        <div><input aria-label={t('ruleTestFilePath')} placeholder="main.go" value={file.path} onChange={(event) => updateCase(caseIndex, { ...testCase, files: testCase.files.map((item, index) => index === fileIndex ? { ...item, path: event.target.value } : item) })} /><button type="button" onClick={() => updateCase(caseIndex, { ...testCase, files: testCase.files.filter((_, index) => index !== fileIndex) })}>{t('remove')}</button></div>
        <textarea aria-label={t('ruleTestFileContent')} rows={6} value={file.content} onChange={(event) => updateCase(caseIndex, { ...testCase, files: testCase.files.map((item, index) => index === fileIndex ? { ...item, content: event.target.value } : item) })} />
      </div>)}
      <button type="button" onClick={() => updateCase(caseIndex, { ...testCase, files: [...testCase.files, { path: '', content: '' }] })}>{t('addRuleTestFile')}</button>
      </div>}
    </fieldset>)}
  </section>
}
