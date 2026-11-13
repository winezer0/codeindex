// formatRuleTestTime displays test durations in whole seconds.
export function formatRuleTestTime(milliseconds: number): string {
  return `${Math.ceil(Math.max(0, milliseconds) / 1000)}s`
}
