export const preferredNodeKinds = ['function', 'method', 'type', 'interface', 'contract']

export const preferredEdgeKinds = ['calls', 'references', 'extends', 'implements', 'provides', 'consumes', 'matches', 'route_to_handler', 'method_dispatch_to']

export function defaultFilterSelection(available: string[], preferred: string[]): string[] {
  const selected = preferred.filter((kind) => available.includes(kind))
  return selected.length > 0 ? selected : available.slice(0, 6)
}
