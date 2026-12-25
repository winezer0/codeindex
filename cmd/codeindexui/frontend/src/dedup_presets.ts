// DedupPreset selects the same ordered plan used by the backend query executor.
export type DedupPreset = 'conservative' | 'balanced' | 'aggressive'
export const dedupPresets: DedupPreset[] = ['conservative', 'balanced', 'aggressive']
export const dedupPresetLabelKeys = { conservative: 'dedupConservative', balanced: 'dedupBalanced', aggressive: 'dedupAggressive' } as const
export const dedupPresetDetailKeys = { conservative: 'dedupConservativeDetail', balanced: 'dedupBalancedDetail', aggressive: 'dedupAggressiveDetail' } as const
