import assert from 'node:assert/strict'
import test from 'node:test'
import { installLabel, marketAssetPath, marketMatches, marketText, type MarketEntry } from '../src/spaces/market.ts'

test('installed public Spaces have a passive Installed label across catalog releases', () => {
  assert.equal(installLabel(true), 'Installed')
  assert.equal(installLabel(true, {state:'installing',received:0,total:1}), 'Installed')
  assert.equal(installLabel(true, {state:'failed',received:0,total:1}), 'Installed')
  assert.equal(installLabel(false), 'Install')
  assert.equal(installLabel(false, {state:'failed',received:0,total:1}), 'Retry')
})
test('catalog search uses localized names and summaries; assets use the Host route', () => {
  const e = {id:'trip',name:{en:'Trip planner','zh-CN':'旅行计划'},summary:{en:'Your itinerary','zh-CN':'安排旅程'},icon:'map'} as MarketEntry
  assert.equal(marketMatches(e, '旅', 'zh-CN'), true)
  assert.equal(marketMatches(e, 'itinerary', 'en'), true)
  assert.equal(marketMatches(e, ' TRIP ', 'en'), true)
  assert.equal(marketMatches(e, 'missing', 'en'), false)
  assert.equal(marketText(e.name, 'fr'), 'Trip planner')
  assert.equal(marketText(e.name, 'zh-TW'), '旅行计划')
  assert.equal(marketAssetPath('trip','cover photo.png'), '/v1/spaces/market/trip/assets/cover%20photo.png')
})
