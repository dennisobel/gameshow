// Run with: npm test --workspace @ontheboard/web
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { regionName, regionOfLanguage, remember, startingRegion } from './region.ts'

const kenya = { code: 'KE', questions: 12 }
const nigeria = { code: 'NG', questions: 7 }

test('a region is called by its name', () => {
  assert.equal(regionName('KE'), 'Kenya')
  assert.equal(regionName('NG'), 'Nigeria')
  assert.equal(regionName(''), 'Global')
  assert.equal(regionName(null), 'Global')
  assert.equal(regionName(undefined), 'Global')
  // A code the browser cannot name is still readable, and never an error.
  assert.equal(regionName('K3'), 'K3')
  assert.ok(regionName('ZZ').length > 0)
})

test('the country in a language tag', () => {
  const cases: Record<string, string> = {
    'en-KE': 'KE',
    'en-ke': 'KE',
    'sw-KE': 'KE',
    en_KE: 'KE',
    'zh-Hant-TW': 'TW',
    'en-US-u-nu-latn': 'US',
    'fil-PH': 'PH',
    en: '',
    sw: '',
    'en-Latn': '', // a script, not a country
    'es-419': '', // a region of the world, not a country
    'x-private': '',
    '': '',
  }
  for (const [tag, want] of Object.entries(cases)) assert.equal(regionOfLanguage(tag), want, tag)
  assert.equal(regionOfLanguage(null), '')
  assert.equal(regionOfLanguage(undefined), '')
})

test('a player who has chosen keeps their choice', () => {
  assert.equal(startingRegion('KE', [kenya, nigeria], 'en-US'), 'KE')
  assert.equal(startingRegion('NG', [kenya, nigeria], 'en-KE'), 'NG')
})

test('a phone that has never chosen starts on its own region if the game offers it, and Global if not', () => {
  assert.equal(startingRegion(null, [kenya], 'en-KE'), 'KE')
  assert.equal(startingRegion(null, [kenya, nigeria], 'en-NG'), 'NG')
  assert.equal(startingRegion(null, [kenya], 'en-US'), '')
  assert.equal(startingRegion(null, [nigeria], 'en-KE'), '') // a Kenyan phone, but Kenya is not on offer
  assert.equal(startingRegion(null, [], 'en-KE'), '')
  assert.equal(startingRegion(null, [kenya], 'sw'), '') // the tag names no country
  assert.equal(startingRegion(null, [kenya], undefined), '')
})

test('a region that is no longer offered is not asked for, and not swapped for a guess', () => {
  assert.equal(startingRegion('KE', [nigeria], 'en-KE'), '')
  assert.equal(startingRegion('KE', [], 'en-US'), '')
  assert.equal(startingRegion('KE', [nigeria], 'en-NG'), '') // even where the browser could name another
})

test('Global is remembered as a choice, not as nothing', () => {
  assert.equal(remember(''), 'global')
  assert.equal(remember('KE'), 'KE')
  // So a player who chose Global on a Kenyan phone is not moved to Kenya the next time.
  assert.equal(startingRegion(remember(''), [kenya], 'en-KE'), '')
  assert.equal(startingRegion(remember('KE'), [kenya], 'en-US'), 'KE')
})
