import type { SpaceRequest } from './bridge'
export type SpaceAsset = { id: string; spaceId: string; name: string; mime: string; bytes: number; width: number; height: number; durationMs: number; status: 'processing' | 'ready' | 'failed'; error?: string; hasThumbnail: boolean; hasPlayback: boolean }
export type MediaProgress = { loaded: number; total: number }
// Expo's native Int64 event counters can arrive as bigint despite the declared number type.
export const mediaProgress = (loaded: number | bigint, total: number | bigint): MediaProgress => ({ loaded: Number(loaded), total: Number(total) })
export type Thumbnail = { url?: string; processing?: boolean }
export interface SpaceMediaTransport {
  remove?(spaceId: string): Promise<void>
  translate?: (key: string) => string
  baseURL(spaceId: string): string
  query: string
  get(spaceId: string, assetId: string): Promise<SpaceAsset>
  retry(spaceId: string, assetId: string): Promise<SpaceAsset>
  thumbnail(spaceId: string, assetId: string): Promise<Thumbnail>
  pick(spaceId: string, kind: string, file: unknown, signal: AbortSignal, progress: (value: MediaProgress) => void): Promise<{ assetId: string } | null>
  open(spaceId: string, assetId: string): Promise<void>
  download(spaceId: string, assetId: string): Promise<void>
}
export const assetPath = (space: string, asset: string) => '/v1/spaces/' + encodeURIComponent(space) + '/assets/' + encodeURIComponent(asset)
export function mediaError(error: unknown) {
  const code = (error as { code?: string; message?: string })?.code || (error as Error)?.message
  const messages: Record<string, string> = {
    space_media_too_large: 'The file is too large.',
    space_media_storage_full: 'The Host has no space left for this file.',
    space_media_invalid: 'This file could not be uploaded.',
  }
  return messages[code ?? ''] || 'File unavailable.'
}
