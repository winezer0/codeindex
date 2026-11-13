import { defineConfig } from 'vitest/config'

export default defineConfig({
  resolve: { preserveSymlinks: true, dedupe: ['react', 'react-dom', 'lucide-react'] },
  test: {
    include: ['src/**/*_test.ts', 'src/**/*_test.tsx'],
    coverage: {
      include: ['src/api.ts', 'src/utils.ts', 'src/pages/security_page.tsx'],
      thresholds: { statements: 70, branches: 70, functions: 70, lines: 70 },
    },
  },
})
