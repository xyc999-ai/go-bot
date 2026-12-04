export const marketPath = '/v1/spaces/market'
export type MarketText = Record<string, string>
export type MarketEntry = {
  id: string; name: MarketText; summary: MarketText; description: MarketText; icon?: string
  maintainer: string; license: string; sourceUrl: string; packageId: string; packageUrl: string
  size: number; assetsUrl?: string; assetBase?: string; screenshots: string[]
}
export type SpaceInstallation = { spaceId: string; catalogUrl: string; packageId: string; packageUrl: string; installedAt: string }
export type MarketOperation = { state: 'downloading' | 'installing' | 'failed'; received: number; total: number; error?: string }
export type MarketView = { catalog: MarketEntry[]; installations: Record<string, SpaceInstallation>; operations: Record<string, MarketOperation>; catalogError?: string }
export const marketText = (text: MarketText, language: string) => text[language] || (language.startsWith('zh') ? text['zh-CN'] : '') || text.en || ''
export const marketAssetPath = (id: string, name: string) => `${marketPath}/${encodeURIComponent(id)}/assets/${encodeURIComponent(name)}`
export function marketMatches(entry: MarketEntry, query: string, language: string) {
  return `${marketText(entry.name, language)} ${marketText(entry.summary, language)}`.toLocaleLowerCase().includes(query.trim().toLocaleLowerCase())
}
export function installLabel(installed: boolean, operation?: MarketOperation) {
  if (installed) return 'Installed'
  if (operation?.state === 'downloading') return 'Downloading…'
  if (operation?.state === 'installing') return 'Installing…'
  if (operation?.state === 'failed') return 'Retry'
  return 'Install'
}
export const packageSize = (bytes: number) => bytes < 1024 * 1024 ? `${Math.max(1, Math.round(bytes / 1024))} KB` : `${(bytes / (1024 * 1024)).toFixed(1)} MB`
