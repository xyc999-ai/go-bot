import { useEffect, useRef } from 'react'
import type { SpaceRow } from './bridge'

const deleteSpaceCopy = 'This will permanently delete this space, its saved data, project files and uploaded files. This cannot be undone.'
export function DeleteSpaceDialog({ space, busy, error, t, onCancel, onDelete }: {
  space: SpaceRow; busy: boolean; error: string; t: (text: string) => string; onCancel: () => void; onDelete: () => void
}) {
  const dialog = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    const opener = document.activeElement
    dialog.current?.showModal()
    return () => {
      const trigger = document.querySelector<HTMLButtonElement>(`[data-space-menu="${space.id}"]`)
      if (trigger) trigger.focus()
      else if (opener instanceof HTMLElement && opener.isConnected) opener.focus()
    }
  }, [space.id])
  return <dialog ref={dialog} className="space-delete-dialog" aria-labelledby="space-delete-title" aria-describedby="space-delete-copy" onCancel={event => { event.preventDefault(); if (!busy) onCancel() }}>
    <h2 id="space-delete-title">{t('Delete space?')}</h2>
    <p className="space-delete-name">{space.title}</p>
    <p id="space-delete-copy">{t(deleteSpaceCopy)}</p>
    {error && <p role="alert" className="feedback">{t(error)}</p>}
    <div className="space-delete-buttons"><button type="button" autoFocus disabled={busy} onClick={onCancel}>{t('Cancel')}</button><button type="button" className="space-destructive-button" disabled={busy} onClick={onDelete}>{t(busy ? 'Deleting…' : 'Delete space')}</button></div>
  </dialog>
}
