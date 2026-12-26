import assert from 'node:assert/strict'
import { test } from 'node:test'
import { filterNotes } from '../src/lib/filter.js'
import { clock, elapsed, fileSize, languageName, percent, usd } from '../src/lib/format.js'
import { orderJobs, stateKey, takeEnded } from '../src/lib/jobs.js'
import { initialChoice } from '../src/lib/prefs.js'
import { noteHash, parseHash } from '../src/lib/route.js'
import { messages, translate } from '../src/messages.js'

test('clock', () => {
  assert.deepEqual([0, 65, 223.9, 3723, -5].map(clock), ['0:00', '1:05', '3:43', '1:02:03', '0:00'])
})

test('elapsed time', () => {
  const started_at = '2026-12-26T09:00:00Z'
  const now = Date.parse('2026-12-26T09:01:30Z')
  assert.equal(elapsed({ started_at: null, finished_at: null }, now), null)
  assert.equal(elapsed({ started_at, finished_at: null }, now), 90)
  assert.equal(elapsed({ started_at, finished_at: '2026-12-26T09:00:10Z' }, now), 10)
})

test('numbers', () => {
  assert.equal(usd(0.0635, 'en'), '$0.06')
  assert.equal(usd(0.0027, 'en', 4), '$0.0027')
  assert.equal(percent(40, 'tr'), '%40')
  assert.equal(percent(40, 'en'), '40%')
  assert.equal(fileSize(1536, 'en'), '1.5 KB')
  assert.equal(fileSize(3 * 1024 ** 3, 'en'), '3 GB')
  assert.equal(languageName('de', 'tr'), 'Almanca')
  assert.equal(languageName('!', 'tr'), '!')
})

test('every stage and status has a text in both languages', () => {
  const stages = ['', 'waiting', 'metadata', 'subtitles', 'audio', 'loading_model', 'transcribing', 'writing']
  const jobs = [
    ...stages.map((stage) => ({ status: 'running', stage })),
    ...['queued', 'failed', 'cancelled', 'interrupted'].map((status) => ({ status })),
    { status: 'done', note_id: 1 }, { status: 'done', note_id: null },
  ]
  for (const lang of ['tr', 'en']) {
    for (const job of jobs) assert.ok(translate(lang, stateKey(job)), `${lang} ${stateKey(job)}`)
  }
  assert.equal(stateKey({ status: 'done', note_id: null }), 'status.noteDeleted')
})

test('both languages have the same keys and parameters', () => {
  const shape = (texts) => Object.entries(texts).map(([k, v]) => `${k} ${(v.match(/\{\w+\}/g) ?? []).sort()}`).sort()
  assert.deepEqual(shape(messages.tr), shape(messages.en))
  assert.equal(translate('en', 'jobs.took', { time: '1:00' }), 'Took 1:00')
  assert.equal(translate('en', 'nope'), undefined)
})

test('filter ignores case, accents and the Turkish i', () => {
  const notes = [{ title: 'API tasarımı', channel: 'İstanbul' }, { title: 'Işık hızı', channel: '' }]
  const titles = (query) => filterNotes(notes, query).map((n) => n.title)
  assert.deepEqual(titles('api'), ['API tasarımı'])
  assert.deepEqual(titles('istanbul TASARIMI'), ['API tasarımı'])
  assert.deepEqual(titles('ışık'), ['Işık hızı'])
  assert.deepEqual(titles('isik'), ['Işık hızı'])
  assert.equal(titles(' ').length, 2)
  assert.equal(titles('yok').length, 0)
})

test('routes', () => {
  assert.deepEqual(parseHash(noteHash(3)), { noteId: 3, section: '' })
  assert.deepEqual(parseHash(noteHash(3, 's2')), { noteId: 3, section: 's2' })
  for (const hash of ['', '#/', '#/notes/x', '#/notes/3/../4', '#s2']) assert.equal(parseHash(hash).noteId, null)
})

test('jobs are shown in the order they run', () => {
  const list = [[5, 'queued'], [4, 'queued'], [3, 'running'], [2, 'failed'], [1, 'done']].map(([id, status]) => ({ id, status }))
  const { active, finished } = orderJobs(list)
  assert.deepEqual(active.map((j) => j.id), [3, 4, 5])
  assert.deepEqual(finished.map((j) => j.id), [2, 1])
})

test('only jobs that end while watched are announced, once', () => {
  const watched = new Set()
  const old = { id: 1, status: 'done' }
  assert.deepEqual(takeEnded(watched, [{ id: 2, status: 'running' }, old]), [])
  assert.deepEqual(takeEnded(watched, [{ id: 2, status: 'done' }, old]), [{ id: 2, status: 'done' }])
  assert.deepEqual(takeEnded(watched, [{ id: 2, status: 'done' }, old]), [])
})

test('a saved choice is used only where it is valid', () => {
  const settings = { language: 'tr', detail: 'normal', details: ['short', 'normal'] }
  assert.deepEqual(initialChoice(null, settings), { language: 'tr', detail: 'normal' })
  assert.deepEqual(initialChoice({ language: 'de', detail: 'gone' }, settings), { language: 'de', detail: 'normal' })
  assert.deepEqual(initialChoice({ language: 'x1', detail: 'short' }, settings), { language: 'tr', detail: 'short' })
})
