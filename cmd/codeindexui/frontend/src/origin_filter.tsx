import { edgeOriginValues, type EdgeOrigin } from './graph_contract'
import { CheckboxFilter } from './components'
import { useI18n } from './i18n'

type OriginFilterProps = {
  label: string
  value: EdgeOrigin[]
  onChange: (value: EdgeOrigin[]) => void
}

// OriginFilter renders the complete evidence-origin contract as a multi-select.
export function OriginFilter({ label, value, onChange }: OriginFilterProps) {
  const { labelOrigin } = useI18n()
  return <CheckboxFilter className="origin-filter" label={label} options={edgeOriginValues} selected={value} labelFor={labelOrigin} defaultValues={[]} onChange={(values) => onChange(values as EdgeOrigin[])} />
}
