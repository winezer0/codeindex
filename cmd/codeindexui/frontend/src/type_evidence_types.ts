export type TypeEvidenceCandidate = {
  target: { id?: string; name?: string; node_kind?: string }
  raw?: string
  annotation?: string
  evidence: { level?: string; source?: string }
  classification: { state?: string }
  reason?: string
}

export type TypeEvidenceSlot = {
  role: string
  return_position?: number
  raw?: string
  annotation?: string
  shape?: string
  evidence: { level?: string; source?: string }
  reason?: string
}

export type TypeEvidenceResult = {
  candidates: TypeEvidenceCandidate[]
  effective: TypeEvidenceCandidate[]
  slots?: TypeEvidenceSlot[]
  capacity?: Array<{ provider?: string; original_count?: number; retained_count?: number; overflowed?: boolean }>
  conflicts?: Array<{ canonical_keys: string[] }>
  used_fallback: boolean
}

export type TypeEvidenceView = { role: string; return_position?: number; result: TypeEvidenceResult }
