import type { SavedProject } from './pages/project_page'

export function storedProjects(): SavedProject[] {
  try {
    return JSON.parse(localStorage.getItem('codeindexui.projects') || '[]') as SavedProject[]
  } catch {
    return []
  }
}

export function projectName(root: string): string {
  const normalized = root.replace(/[\\/]+$/, '')
  return normalized.split(/[\\/]/).pop() || root
}

export function persistProjects(projects: SavedProject[]): void {
  localStorage.setItem('codeindexui.projects', JSON.stringify(projects.slice(0, 12)))
}
