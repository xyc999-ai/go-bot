import { useState } from 'react'
import { ActivityIndicator, Pressable, Text, View } from 'react-native'
import { Archive, Eye, EyeOff, Pin, Trash2, type LucideIcon } from 'lucide-react-native'
import { useSpaceCache } from '../../frontend/src/spaces/cacheContext'
import { spacePath, type SpaceRow } from '../../frontend/src/spaces/bridge'
import { Sheet, SheetScroll, Hint } from './ui'
import { useLocale } from './locale'

export function SpaceActionsSheet({ space, onClose, onUpdated }: { space: SpaceRow; onClose: () => void; onUpdated: () => void }) {
  const cache = useSpaceCache(), { t } = useLocale()
  const [confirming, setConfirming] = useState(false), [busy, setBusy] = useState(false), [error, setError] = useState('')
  async function update(changes: Partial<SpaceRow>) {
    if (busy) return
    setBusy(true); setError('')
    try {
      await cache.request(spacePath(space.id), { method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ ...space, ...changes }) })
      void cache.refresh(space.id).catch(() => {})
      onUpdated(); onClose()
    } catch { setError('Could not update. Please retry.') }
    finally { setBusy(false) }
  }
  async function remove() {
    if (busy) return
    setBusy(true); setError('')
    try { await cache.deleteSpace(space.id); onClose() }
    catch { setError('Could not delete space. Please retry.') }
    finally { setBusy(false) }
  }
  function action(label: string, Icon: LucideIcon, onPress: () => void, destructive = false) {
    const color = destructive ? '#c33d3d' : '#252525'
    return <Pressable accessibilityRole="button" disabled={busy} onPress={onPress} style={({ pressed }) => ({ minHeight: 52, flexDirection: 'row', alignItems: 'center', gap: 14, paddingHorizontal: 14, borderRadius: 12, backgroundColor: pressed ? '#e9e9ec' : 'transparent', opacity: busy ? .5 : 1 })}>
      <Icon size={21} strokeWidth={1.7} color={color} /><Text style={{ color, fontSize: 16, fontWeight: '400' }}>{t(label)}</Text>
    </Pressable>
  }
  return <Sheet title={t(confirming ? 'Delete space?' : 'Space actions')} onClose={onClose} beforeDismiss={dismiss => { if (!busy) dismiss() }}>{() => <SheetScroll>
    <Text numberOfLines={2} style={{ fontSize: 17, lineHeight: 24, fontWeight: '500', color: '#252525', marginBottom: 8 }}>{space.title}</Text>
    {confirming ? <>
      <Text style={{ fontSize: 14, lineHeight: 23, color: '#737373' }}>{t('This will permanently delete this space, its saved data, project files and uploaded files. This cannot be undone.')}</Text>
      <View style={{ flexDirection: 'row', gap: 10, marginTop: 22 }}>
        <Pressable accessibilityRole="button" disabled={busy} onPress={() => { setConfirming(false); setError('') }} style={{ flex: 1, minHeight: 48, borderRadius: 14, backgroundColor: '#e9e9ec', alignItems: 'center', justifyContent: 'center' }}><Text style={{ color: '#333', fontSize: 15 }}>{t('Cancel')}</Text></Pressable>
        <Pressable accessibilityRole="button" disabled={busy} onPress={() => void remove()} style={{ flex: 1, minHeight: 48, borderRadius: 14, backgroundColor: '#c33d3d', flexDirection: 'row', gap: 8, alignItems: 'center', justifyContent: 'center', opacity: busy ? .6 : 1 }}>
          {busy && <ActivityIndicator color="#fff" size="small" />}<Text style={{ color: '#fff', fontSize: 15, fontWeight: '500' }}>{t(busy ? 'Deleting…' : 'Delete space')}</Text>
        </Pressable>
      </View>
    </> : <View>
      {action(space.pinned ? 'Unpin' : 'Pin', Pin, () => void update({ pinned: !space.pinned }))}
      {action(space.hidden ? 'Show' : 'Hide', space.hidden ? Eye : EyeOff, () => void update({ hidden: !space.hidden }))}
      {action(space.archived ? 'Restore' : 'Archive', Archive, () => void update({ archived: !space.archived }))}
      <View style={{ height: 1, backgroundColor: '#e1e1e5', marginVertical: 6 }} />
      {action('Delete space', Trash2, () => setConfirming(true), true)}
    </View>}
    <Hint error>{t(error)}</Hint>
  </SheetScroll>}</Sheet>
}
