import type { AuditReport } from '../audit/types'

// Status describes the audit connection and its latest rule report.
export type Status = {
  ready: boolean
  root?: string
  include_test_files?: boolean
  report?: AuditReport
}
