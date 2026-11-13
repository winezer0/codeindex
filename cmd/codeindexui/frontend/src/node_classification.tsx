import { Badge } from './components'
import { useI18n, type MessageKey } from './i18n'

export const moduleClassMessageKeys: Record<number, MessageKey> = { 0: 'moduleClassUnknown', 1: 'moduleClassLocalProject', 2: 'moduleClassWorkspace', 3: 'moduleClassStandardLibrary', 4: 'moduleClassSystem', 5: 'moduleClassDependency', 6: 'moduleClassGenerated' }
export const resolutionStateMessageKeys: Record<number, MessageKey> = { 0: 'stateUnspecified', 1: 'stateUnresolved', 2: 'stateResolved', 3: 'stateAmbiguous', 4: 'stateMissing', 5: 'stateExternal' }
export const declarationOriginMessageKeys: Record<number, MessageKey> = { 0: 'declarationOriginSource', 1: 'declarationOriginInline', 2: 'declarationOriginGenerated', 3: 'declarationOriginSynthetic' }

// NodeEnumBadge preserves the node catalog's localized classification style.
export function NodeEnumBadge({ value, keys, category }: { value?: string | number; keys: Record<number, MessageKey>; category?: 'module' | 'resolution' | 'origin' }) {
  const { t } = useI18n()
  const effectiveValue = moduleClassValue(value, keys)
  const label = nodeEnumLabel(effectiveValue, keys, t)
  const resolvedCategory = category || (keys === moduleClassMessageKeys ? 'module' : keys === resolutionStateMessageKeys ? 'resolution' : 'origin')
  return <Badge tone={nodeEnumTone(resolvedCategory, effectiveValue)}>{label === undefined || label === '' ? t('detailEmpty') : label}</Badge>
}

// moduleClassValue restores the enum zero omitted by the module-class JSON contract.
function moduleClassValue(value: string | number | undefined, keys: Record<number, MessageKey>): string | number | undefined {
  return keys === moduleClassMessageKeys && value === undefined ? 0 : value
}

// formatLocalizedEnum shares module-class defaults across detail and badge views.
export function formatLocalizedEnum(value: string | number | undefined, keys: Record<number, MessageKey>, t: (key: MessageKey) => string): string | number | undefined {
  const effectiveValue = moduleClassValue(value, keys)
  return typeof effectiveValue === 'number' && keys[effectiveValue] ? `${effectiveValue} (${t(keys[effectiveValue])})` : effectiveValue
}

// nodeEnumLabel translates known values and preserves unrecognized values.
function nodeEnumLabel(value: string | number | undefined, keys: Record<number, MessageKey>, t: (key: MessageKey) => string): string | number | undefined {
  return typeof value === 'number' && keys[value] ? t(keys[value]) : value
}

// nodeEnumTone maps classification values to the existing catalog badge tones.
function nodeEnumTone(category: 'module' | 'resolution' | 'origin', value?: string | number): string {
  if (category === 'resolution') {
    return ({ 1: 'resolution-unresolved', 2: 'resolution-resolved', 3: 'resolution-ambiguous', 4: 'resolution-missing', 5: 'resolution-external' } as Record<number, string>)[Number(value)] || 'resolution-unspecified'
  }
  if (category === 'module') {
    return ({ 1: 'info', 2: 'info', 3: 'relation', 4: 'info', 5: 'medium', 6: 'low' } as Record<number, string>)[Number(value)] || ''
  }
  return 'relation'
}
