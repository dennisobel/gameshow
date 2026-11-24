// Holds src/lib/regions.ts to what it promises: the 249 officially assigned ISO 3166-1
// alpha-2 codes, each once, each of which this runtime can name. A hand-typed list of
// that length is exactly where a typo hides (a code that exists but is the wrong one
// would still "work", so the count and the names are what catch it).
//
//   node apps/backoffice/scripts/check-regions.mjs
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

const source = readFileSync(fileURLToPath(new URL('../src/lib/regions.ts', import.meta.url)), 'utf8')
const block = source.match(/COUNTRY_CODES = \[([\s\S]*?)\] as const/)
if (!block) throw new Error('could not find COUNTRY_CODES in regions.ts')
const codes = [...block[1].matchAll(/'([A-Z]{2})'/g)].map((m) => m[1])

const problems = []
if (codes.length !== 249) problems.push(`expected 249 codes, found ${codes.length}`)

const seen = new Set()
for (const c of codes) {
  if (seen.has(c)) problems.push(`${c} is listed twice`)
  seen.add(c)
}

const names = new Intl.DisplayNames(['en'], { type: 'region', fallback: 'none' })
for (const c of codes) {
  const n = names.of(c)
  if (!n || n === c) problems.push(`${c} has no name in this runtime`)
}

// The other direction: every code the runtime can name should be in the list, or a real
// country is missing. The runtime also keeps names for codes that are not countries in
// the standard today, and those are expected and listed here:
//   - exceptionally reserved or user-assigned: AC CP DG EA EU EZ IC TA UN XA XB XK ZZ QO
//   - withdrawn, and kept by browsers as aliases of their successors: AN (Netherlands
//     Antilles), BU (Burma), CQ (Sark), CS and YU (Yugoslavia), DD (East Germany),
//     DY (Dahomey), FX (metropolitan France), HV (Upper Volta), NH (New Hebrides),
//     RH (Rhodesia), SU (USSR), TP (East Timor), VD (North Vietnam), YD (South Yemen),
//     ZR (Zaire), and UK, an alias of GB, which is the assigned code for the UK.
const notCountries = new Set([
  'AC', 'CP', 'DG', 'EA', 'EU', 'EZ', 'IC', 'TA', 'UN', 'XA', 'XB', 'XK', 'ZZ', 'QO',
  'AN', 'BU', 'CQ', 'CS', 'DD', 'DY', 'FX', 'HV', 'NH', 'RH', 'SU', 'TP', 'UK', 'VD', 'YD', 'YU', 'ZR',
])
const missing = []
for (let a = 65; a <= 90; a++) {
  for (let b = 65; b <= 90; b++) {
    const c = String.fromCharCode(a) + String.fromCharCode(b)
    const n = names.of(c)
    if (n && n !== c && !seen.has(c) && !notCountries.has(c)) missing.push(`${c} (${n})`)
  }
}
if (missing.length) problems.push(`the runtime names codes that are not in the list: ${missing.join(', ')}`)

if (problems.length) {
  console.error('regions.ts is wrong:\n  - ' + problems.join('\n  - '))
  process.exit(1)
}
console.log(`regions.ts ok: ${codes.length} codes, all unique, all named (Kenya = ${names.of('KE')}, Nigeria = ${names.of('NG')}).`)
