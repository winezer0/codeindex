export type ImportBinding = {
  workspace_id: string
  repo_prefix: string
  project_id: string
  scope_id: string
  file_path: string
  language: string
  import_site_id: string
  raw_import_path: string
  import_path: string
  local_name: string
  imported_name: string
  exported_name: string
  declared_package_name: string
  unit_hint: { unit_kind: string; module_id: string; logical_path: string; display_name: string }
  target_unit_id: string
  candidate_unit_ids: string[]
  binding_kind: string
  start_line: number
  start_col: number
  binding_ordinal: number
  resolution_source: string
  origin: string
  module_class: number
  resolution_state: number
}

export type ImportBindingUnitGroup = {
  identity: string
  hint_unit_kind: string
  hint_module_id: string
  hint_logical_path: string
  hint_display_name: string
  target_unit_id: string
  candidate_unit_ids: string[]
  resolution_state: number
  binding_count: number
  bindings: ImportBinding[]
}

export type ImportBindingFileGroup = {
  identity: string
  workspace_id: string
  repo_prefix: string
  project_id: string
  scope_id: string
  file_path: string
  binding_count: number
  units: ImportBindingUnitGroup[]
}

export type ImportBindingResponse = {
  files: ImportBindingFileGroup[]
  total_files: number
  total_bindings: number
  page: number
  page_size: number
  total_pages: number
}
