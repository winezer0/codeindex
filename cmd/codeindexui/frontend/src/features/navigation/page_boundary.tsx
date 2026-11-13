import { Component, type ReactNode } from 'react'

import { useI18n } from '../../i18n'

type BoundaryProps = { children: ReactNode; fallback: ReactNode }

// PageErrorBoundary keeps page failures inside the content area.
class PageErrorBoundary extends Component<BoundaryProps, { failed: boolean }> {
  state = { failed: false }

  // getDerivedStateFromError switches failed page content to its recovery controls.
  static getDerivedStateFromError() {
    return { failed: true }
  }

  // render leaves the surrounding navigation and workspace controls available.
  render() {
    return this.state.failed ? this.props.fallback : this.props.children
  }
}

// PageBoundary provides localized recovery for rejected chunks and page render errors.
export function PageBoundary({ children }: { children: ReactNode }) {
  const { t } = useI18n()
  return <PageErrorBoundary fallback={
    <section role="alert" className="panel">
      <h2>{t('pageLoadFailed')}</h2>
      <p>{t('pageLoadRecovery')}</p>
      <a href={window.location.href}>{t('reloadPage')}</a>
    </section>
  }>{children}</PageErrorBoundary>
}
