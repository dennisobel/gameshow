// Run with: npm test --workspace @ontheboard/backoffice
//
// These are the same cases as apps/api/internal/editorial: the editor tells somebody a
// board is wrong as they type, and the server refuses it when they save. If the two ever
// disagree about what is wrong, somebody is told "fine" and then refused, or told "no"
// about something the server would have taken.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { LIMITS, checkDraft, normalize, parsePasted, sortedRows, tidy, type RowDraft } from './rules.ts'

const row = (text: string, points: string, key = text || Math.random().toString(36)): RowDraft => ({ key, text, points })

const valid = () => ({
  prompt: 'Name something you would eat with ugali.',
  category: 'food',
  rows: [row('Sukuma wiki', '38'), row('Nyama choma', '22'), row('Beans', '14'), row('Fish', '9'), row('Cabbage', '6')],
})

test('a valid question has nothing wrong with it', () => {
  const c = checkDraft(valid())
  assert.equal(c.ok, true)
  assert.equal(c.publishable, true)
  assert.equal(c.total, 89)
  assert.equal(c.filled, 5)
  assert.deepEqual(c.warnings, [])
})

test('pasted text matches typed text', () => {
  assert.equal(tidy('Name something people don’t say  out loud\n.'), "Name something people don't say out loud .")
  assert.equal(normalize('Don’t'.replace('’', "'")), normalize('DONT'))
})

test('normalize matches the Go function for the cases that pin it', () => {
  const cases: Record<string, string> = {
    'Name something people forget when they leave the house.': 'name something people forget when they leave the house',
    "Name something people DON'T tell their boss!": 'name something people dont tell their boss',
    '  Name   a   place\tto eat?? ': 'name a place to eat',
    "Name a 5-star hotel's perk.": 'name a 5 star hotels perk',
    'Café au lait': 'café au lait',
    '': '',
    '!!!': '',
  }
  for (const [input, want] of Object.entries(cases)) assert.equal(normalize(input), want, input)
})

test('prompt length', () => {
  const d = valid()
  d.prompt = 'Too short'
  assert.ok(checkDraft(d).prompt)
  d.prompt = '   '
  assert.ok(checkDraft(d).prompt)
  d.prompt = 'Name ' + 'something '.repeat(20) + 'here.'
  assert.ok(checkDraft(d).prompt)
  // counted in characters a person sees, not bytes
  d.prompt = 'é'.repeat(LIMITS.maxPrompt)
  assert.equal(checkDraft(d).prompt, undefined)
  // between the soft and hard limit: allowed, with a warning
  d.prompt = 'Name something ' + 'x'.repeat(LIMITS.softPrompt)
  const c = checkDraft(d)
  assert.equal(c.prompt, undefined)
  assert.equal(c.ok, true)
  assert.equal(c.warnings.length, 1)
})

test('a category is required', () => {
  const d = valid()
  d.category = ''
  const c = checkDraft(d)
  assert.ok(c.category)
  assert.equal(c.ok, false)
})

test('an answer row nobody filled in is ignored', () => {
  const d = valid()
  d.rows.push(row('', ''), row('  ', ' '))
  const c = checkDraft(d)
  assert.equal(c.ok, true)
  assert.equal(c.filled, 5)
})

test('answer problems point at the row, as typed', () => {
  const d = valid()
  d.rows[1] = row('', '20') // no words
  d.rows[2] = row('Beans', '0') // no points
  d.rows[3] = row('Fish', '101') // too many
  d.rows[4] = row('beans', '6') // the same as row 2 (index 2)
  const c = checkDraft(d)
  assert.ok(c.rows[1]?.text)
  assert.ok(c.rows[2]?.points)
  assert.ok(c.rows[3]?.points)
  assert.ok(c.rows[4]?.text)
  assert.match(c.rows[4].text!, /row 3/)
  assert.equal(c.ok, false)
})

test('duplicate answers ignore case, punctuation and spacing', () => {
  const d = valid()
  d.rows = [row('Nyama Choma', '30'), row('nyama   choma!', '20'), row('Ugali', '10'), row('Rice', '5')]
  assert.ok(checkDraft(d).rows[1]?.text)
})

test('points are people out of one hundred', () => {
  const d = valid()
  d.rows = [row('A one', '50'), row('A two', '30'), row('A three', '20'), row('A four', '1')]
  assert.ok(checkDraft(d).board)
  d.rows = [row('A one', '50'), row('A two', '30'), row('A three', '10'), row('A four', '10')]
  assert.equal(checkDraft(d).board, undefined)
})

test('points must be whole numbers', () => {
  for (const bad of ['', '0', '101', '12.5', '-3', 'ten', '1e2']) {
    const d = valid()
    d.rows[0] = row('Sukuma wiki', bad)
    assert.ok(checkDraft(d).rows[0]?.points, `"${bad}" should be refused`)
  }
})

test('too many answers', () => {
  const d = valid()
  d.rows = Array.from({ length: 9 }, (_, i) => row(`Answer ${String.fromCharCode(65 + i)}`, '10'))
  assert.ok(checkDraft(d).board)
})

test('a draft may be half written but a live question may not', () => {
  const d = valid()
  d.rows = d.rows.slice(0, 2)
  const c = checkDraft(d)
  assert.equal(c.ok, true, 'two answers can be saved as a draft')
  assert.equal(c.publishable, false)
  assert.match(c.publish!, /at least 4/)
})

test('the board is sorted by points and ties keep the order written', () => {
  const rows = [row('Low', '5'), row('First tie', '20'), row('High', '40'), row('Second tie', '20')]
  assert.deepEqual(sortedRows(rows).map((r) => r.text), ['High', 'First tie', 'Second tie', 'Low'])
  const c = checkDraft({ prompt: valid().prompt, category: 'food', rows })
  assert.deepEqual(c.ties, [[1, 2]])
  assert.equal(c.ok, true, 'ties are allowed')
})

test('rows still being typed sort last rather than breaking the order', () => {
  const rows = [row('Typing', ''), row('Done', '30'), row('Half', '1x')]
  assert.deepEqual(sortedRows(rows).map((r) => r.text), ['Done', 'Typing', 'Half'])
})

test('pasting a list from a spreadsheet', () => {
  assert.deepEqual(parsePasted('Keys\t34\nPhone\t26\nWallet\t15%'), [
    { text: 'Keys', points: '34' },
    { text: 'Phone', points: '26' },
    { text: 'Wallet', points: '15' },
  ])
})

test('pasting a list from a document', () => {
  assert.deepEqual(parsePasted('Keys 34\r\nCar keys   26 \n\nTo turn the lights off 8%\nID'), [
    { text: 'Keys', points: '34' },
    { text: 'Car keys', points: '26' },
    { text: 'To turn the lights off', points: '8' },
    { text: 'ID', points: '' },
  ])
})

test('a number inside an answer is not mistaken for its points', () => {
  assert.deepEqual(parsePasted('Top 10 songs 12\nSomething else 7'), [
    { text: 'Top 10 songs', points: '12' },
    { text: 'Something else', points: '7' },
  ])
  // a line that is only a number is an answer, not a score for nothing
  assert.deepEqual(parsePasted('42\nForty'), [
    { text: '42', points: '' },
    { text: 'Forty', points: '' },
  ])
})

test('a single ordinary phrase is not a pasted list', () => {
  assert.deepEqual(parsePasted('Keys'), [])
  assert.deepEqual(parsePasted('Car keys 34'), [])
})

test('a lone spreadsheet row with a tab is a list of one', () => {
  assert.deepEqual(parsePasted('Keys\t34'), [{ text: 'Keys', points: '34' }])
})
