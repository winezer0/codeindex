import { useEffect, useRef, type ReactNode } from 'react'

// useCandidatePopoverDismissal closes a candidate popover only after focus or pointer input leaves its complete surface.
export function useCandidatePopoverDismissal(open: boolean, onDismiss: () => void) {
  const rootRef = useRef<HTMLDivElement>(null)
  const dismissRef = useRef(onDismiss)
  dismissRef.current = onDismiss

  useEffect(() => {
    if (!open) return
    const closeOutside = (event: PointerEvent) => {
      if (!rootRef.current?.contains(event.target as Node)) dismissRef.current()
    }
    const closeAfterFocusLeaves = (event: FocusEvent) => {
      if (!rootRef.current?.contains(event.target as Node)) dismissRef.current()
    }
    document.addEventListener('pointerdown', closeOutside)
    document.addEventListener('focusin', closeAfterFocusLeaves)
    return () => {
      document.removeEventListener('pointerdown', closeOutside)
      document.removeEventListener('focusin', closeAfterFocusLeaves)
    }
  }, [open])
  return rootRef
}

// MultiSelectCandidateOption renders one whole-row toggle without moving pointer focus away from the search input.
export function MultiSelectCandidateOption({ selected, disabled = false, onToggle, children }: {
  selected: boolean
  disabled?: boolean
  onToggle: () => void
  children: ReactNode
}) {
  return (
    <button
      type="button"
      className="node-result-option"
      role="option"
      aria-selected={selected}
      disabled={disabled}
      onMouseDown={(event) => event.preventDefault()}
      onClick={onToggle}
    >
      <span className="node-result-checkbox" data-checked={selected} aria-hidden="true" />
      <span className="node-result-content">{children}</span>
    </button>
  )
}

// MultiSelectCandidatePopover renders shared multi-select results and their compact confirmation action.
export function MultiSelectCandidatePopover({ id, open, selectedCount, confirmLabel, onConfirm, emptyMessage, children }: {
  id: string
  open: boolean
  selectedCount: number
  confirmLabel: string
  onConfirm: () => void
  emptyMessage?: string
  children: ReactNode
}) {
  if (!open) return null
  return (
    <div className="node-results candidate-popover">
      <div className="candidate-popover-list" id={id} role="listbox" aria-multiselectable="true">
        {emptyMessage ? <div className="candidate-popover-empty" role="status">{emptyMessage}</div> : children}
      </div>
      {(!emptyMessage || selectedCount > 0) && <div className="node-results-actions">
        <button type="button" className="primary" disabled={selectedCount === 0} onClick={onConfirm}>{confirmLabel}</button>
      </div>}
    </div>
  )
}
