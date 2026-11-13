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
