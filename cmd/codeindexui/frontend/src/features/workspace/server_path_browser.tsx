import { useEffect, useState } from 'react'
import { ArrowUp, Database, Folder, HardDrive, Home } from 'lucide-react'

import { ErrorBanner, Modal } from '../../components'
import { useI18n } from '../../i18n'
import { browseServerPath, type ServerPathBrowseKind, type ServerPathListing } from './api'

type Props = {
  kind: ServerPathBrowseKind
  initialPath: string
  onBusyChange: (busy: boolean) => void
  onClose: () => void
  onSelect: (path: string) => void
}

// ServerPathBrowser navigates server-visible directories and returns a selected project root.
export function ServerPathBrowser({ kind, initialPath, onBusyChange, onClose, onSelect }: Props) {
  const { t } = useI18n()
  const [path, setPath] = useState(initialPath)
  const [listing, setListing] = useState<ServerPathListing>()
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')

  useEffect(() => {
    const controller = new AbortController()
    setLoading(true)
    setError('')
    onBusyChange(true)
    browseServerPath(kind, path, controller.signal)
      .then(setListing)
      .catch((cause) => {
        if ((cause as Error).name !== 'AbortError') setError((cause as Error).message || t('browseFailed'))
      })
      .finally(() => {
        if (!controller.signal.aborted) {
          setLoading(false)
          onBusyChange(false)
        }
      })
    return () => {
      controller.abort()
      onBusyChange(false)
    }
  }, [kind, onBusyChange, path, t])

  const title = kind === 'directory' ? t('selectCodeDirectory') : kind === 'database' ? t('selectDatabase') : t('selectFile')
  const entries = listing?.entries || []
  const locations = listing?.locations || []
  const hasSelectableEntries = entries.some((entry) => kind === 'directory' ? entry.kind === 'directory' : entry.kind === 'file')
  const hasResults = locations.length > 0 || hasSelectableEntries

  return <Modal open title={title} className="server-path-browser" onClose={onClose} closeLabel={t('cancel')} footer={<div className="modal-actions">
    {kind === 'directory' && <button type="button" className="primary" disabled={loading || !listing?.path} onClick={() => listing?.path && onSelect(listing.path)}>{t('browseSelectCurrentDirectory')}</button>}
    <button type="button" onClick={onClose}>{t('cancel')}</button>
  </div>}>
    <div className="server-path-browser-content">
      <div className="server-path-browser-toolbar">
        <button type="button" onClick={() => setPath('')} disabled={loading} aria-label={t('browseLocations')}><HardDrive size={15} />{t('browseLocations')}</button>
        <button type="button" onClick={() => setPath(listing?.parent || '')} disabled={loading || !listing?.parent} aria-label={t('browseParent')}><ArrowUp size={15} />{t('browseParent')}</button>
        <span className="server-path-browser-current" title={listing?.path || ''}>{listing?.path || t('browseLocations')}</span>
      </div>
      {error && <ErrorBanner message={error} />}
      {loading && <p className="muted server-path-browser-status">{t('browseLoading')}</p>}
      {!loading && !error && !hasResults && <p className="muted server-path-browser-status">{t(kind === 'database' ? 'browseNoDatabases' : kind === 'file' ? 'browseNoFiles' : 'browseNoDirectories')}</p>}
      {!loading && <ul className="server-path-browser-list">
        {locations.map((location) => <li key={location.path}>
          <button type="button" onClick={() => setPath(location.path)}>
            {location.kind === 'home' ? <Home size={16} /> : <HardDrive size={16} />}
            <span>{location.kind === 'home' ? t('browseHome') : location.path}</span>
          </button>
        </li>)}
        {entries.map((entry) => <li key={entry.path}>
          <button type="button" onClick={() => entry.kind === 'directory' ? setPath(entry.path) : onSelect(kind === 'database' ? listing?.path || '' : entry.path)}>
            {entry.kind === 'directory' ? <Folder size={16} /> : <Database size={16} />}
            <span>{entry.name}</span>
          </button>
        </li>)}
      </ul>}
    </div>
  </Modal>
}
