import { useEffect, useState, useSyncExternalStore } from 'react'
import { Globe, X, ZoomIn, ZoomOut } from 'lucide-react'
import { browserTitle, operationLabel, type SessionBrowserState } from './store'
import './browser.css'

export function BrowserCard({ store, browserKey, onClose, t }: { store: SessionBrowserState; browserKey: string; onClose: () => void; t: (text: string) => string }) {
  const session = useSyncExternalStore(store.subscribe, () => store.get(browserKey))
  const [expanded, setExpanded] = useState(false), [zoom, setZoom] = useState(1), [switching, setSwitching] = useState(false), [failed, setFailed] = useState(false)
  useEffect(() => { if (!expanded) return; const key = (event: KeyboardEvent) => { if (event.key === 'Escape') setExpanded(false) }; document.addEventListener('keydown', key); return () => document.removeEventListener('keydown', key) }, [expanded])
  if (!session) return null
  const title = browserTitle(session, t('Browser')), status = t(operationLabel(session.latestOperation))
  const select = async (id: string) => { setSwitching(true); setFailed(false); try { await store.selectTab(browserKey, id); setZoom(1) } catch { setFailed(true) } finally { setSwitching(false) } }
  return <>
    <div className="chat-browser-card">
      <button type="button" className="browser-dismiss" aria-label={t('Close browser preview')} onClick={onClose}><X size={15} /></button>
      <button type="button" className="browser-open" aria-label={t('Expand browser')} onClick={() => setExpanded(true)}>
        <span className="browser-card-preview">{session.frame ? <img src={session.frame} alt={t('Live browser page')} /> : <span className="browser-placeholder"><Globe size={32} />{t('Waiting for page…')}</span>}</span>
        <span className="browser-card-info"><Globe size={29} strokeWidth={1.65} /><span><strong>{title}</strong><small>{status}{session.latestOperation ? ` · ${session.latestOperation.action.replaceAll('_', ' ')}` : ''}</small></span></span>
      </button>
    </div>
    {expanded && <div className="browser-detail-backdrop" onClick={() => setExpanded(false)}><section className="browser-detail" role="dialog" aria-modal="true" aria-label={t('Browser')} onClick={event => event.stopPropagation()}>
      <header><Globe size={20} /><strong>{title}</strong><span>{t(session.connected ? 'Connected' : 'Disconnected')}</span><button type="button" aria-label={t('Collapse browser')} onClick={() => setExpanded(false)} autoFocus><X size={20} /></button></header>
      <nav className="browser-detail-tabs" aria-label={t('Browser tabs')}>{session.tabs.map(tab => <button type="button" key={tab.tabId} disabled={switching} aria-pressed={tab.active} title={tab.url} onClick={() => void select(tab.tabId)}>{tab.label || tab.title || tab.url || tab.tabId}</button>)}</nav>
      <div className="browser-detail-address">{session.url || t('Waiting for page…')}</div>
      <div className="browser-detail-viewport">{session.frame ? <img src={session.frame} alt={t('Live browser page')} style={{ width: `${zoom * 100}%` }} /> : <div className="browser-placeholder">{t('Waiting for page…')}</div>}</div>
      <footer><span role="status">{failed ? t('Could not switch browser tab. Try again.') : `${status}${session.latestOperation ? ' · ' + session.latestOperation.action.replaceAll('_', ' ') : ''}`}</span><button type="button" aria-label={t('Zoom out')} onClick={() => setZoom(value => Math.max(1, value - .5))}><ZoomOut size={18} /></button><span>{Math.round(zoom * 100)}%</span><button type="button" aria-label={t('Zoom in')} onClick={() => setZoom(value => Math.min(4, value + .5))}><ZoomIn size={18} /></button></footer>
    </section></div>}
  </>
}
