import assert from 'node:assert/strict'
import { test } from 'node:test'
import { filterNotes, highlight } from '../src/lib/filter.js'
import { clock, elapsed, fileSize, languageName, percent, usd } from '../src/lib/format.js'
import { activeJobs, endKey, openProblems, stepOf, STEPS, takeEnded } from '../src/lib/jobs.js'
import { languageOptions } from '../src/lib/languages.js'
import { fileName, obsidianLink } from '../src/lib/export.js'
import { initialChoice } from '../src/lib/prefs.js'
import { problemKey } from '../src/lib/problems.js'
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

test('every stage belongs to a step with a text', () => {
  const steps = ['', 'waiting', 'metadata', 'subtitles', 'audio', 'loading_model', 'transcribing', 'writing']
    .map((stage) => STEPS[stepOf({ stage })])
  assert.deepEqual(steps, ['fetch', 'fetch', 'fetch', 'fetch', 'fetch', 'listen', 'listen', 'write'])
  for (const step of STEPS) assert.ok(translate('tr', `step.${step}`))
})

test('errors of the server become advice', () => {
  const cases = {
    key: ['ANTHROPIC_API_KEY is empty in .env', '.env not found: copy .env.example to .env and add your API key',
      'write notes: the Anthropic API rejected the key; check ANTHROPIC_API_KEY in .env'],
    limit: ['write notes: reserve model call: monthly spending limit: $4.9 of $5.00 is spent and this call could cost up to $0.2'],
    notMedia: ['whisper: this is not a video or audio file, or it is damaged'],
    silent: ['whisper: the video has no sound', 'no speech found in the video'],
    fileGone: ['the video file is no longer there: open x', 'the uploaded file is no longer available: upload it again'],
    live: ['live streams are supported only after the recording is ready', 'fetch metadata: yt-dlp: [youtube] x: This live event will begin in 2 hours.'],
    unavailable: ['fetch metadata: yt-dlp: [youtube] x: Private video. Sign in if you\'ve been granted access', 'yt-dlp: [youtube] x: Video unavailable'],
    refused: ['download audio: yt-dlp: unable to download video data: HTTP Error 403: Forbidden'],
    offline: ['yt-dlp: Unable to download API page: [Errno 11001] getaddrinfo failed', 'call Claude: Post "x": dial tcp: lookup x: no such host'],
    memory: ['whisper: RuntimeError: CUDA failed with error out of memory'],
    other: ['', 'the model did not return timestamped sections'],
  }
  for (const [key, errors] of Object.entries(cases)) {
    for (const error of errors) assert.equal(problemKey({ status: 'failed', error }), `problem.${key}`, error)
    for (const lang of ['tr', 'en']) assert.ok(translate(lang, `problem.${key}`), key)
  }
  assert.equal(problemKey({ status: 'interrupted', error: '' }), 'problem.interrupted')
})

test('languages are offered by name', () => {
  const tr = languageOptions('tr', 'tr')
  assert.deepEqual(tr.slice(0, 3).map((o) => o.label), ['Türkçe', 'İngilizce', 'Almanca'])
  assert.equal(tr.filter((o) => o.value === 'tr').length, 1)
  // A language from the settings file stays available.
  assert.ok(languageOptions('en', 'sv').some((o) => o.value === 'sv' && o.label === 'Swedish'))
})

test('both languages have the same keys and parameters', () => {
  const shape = (texts) => Object.entries(texts).map(([k, v]) => `${k} ${(v.match(/\{\w+\}/g) ?? []).sort()}`).sort()
  assert.deepEqual(shape(messages.tr), shape(messages.en))
  assert.equal(translate('en', 'work.elapsed', { time: '1:00' }), '1:00 so far')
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
  assert.equal(titles('sarimi').length, 0)
  assert.equal(titles('tasar').length, 1)
})

test('the found words are marked in the original text', () => {
  const hits = (text, query) => highlight(text, query).filter((p) => p.hit).map((p) => p.text)
  assert.deepEqual(highlight('Işık hızı', 'isik'), [{ text: 'Işık', hit: true }, { text: ' hızı', hit: false }])
  assert.deepEqual(hits('İSTANBUL ve istanbul', 'istanbul'), ['İSTANBUL', 'istanbul'])
  assert.deepEqual(hits('😀 o\u0308zet', 'ÖZET'), ['o\u0308zet'])
  assert.deepEqual(hits('kolay olaylar, olay', 'olay'), ['olay', 'olay'])
  assert.deepEqual(hits('abc', ' '), [])
  assert.deepEqual(highlight('', 'a'), [])
})

test('routes', () => {
  assert.deepEqual(parseHash(noteHash(3)), { noteId: 3, section: '' })
  assert.deepEqual(parseHash(noteHash(3, 's2')), { noteId: 3, section: 's2' })
  for (const hash of ['', '#/', '#/notes/x', '#/notes/3/../4', '#s2']) assert.equal(parseHash(hash).noteId, null)
})

test('jobs are shown in the order they run', () => {
  const list = [[5, 'queued'], [4, 'queued'], [3, 'running'], [2, 'failed'], [1, 'done']].map(([id, status]) => ({ id, status }))
  assert.deepEqual(activeJobs(list).map((j) => j.id), [3, 4, 5])
})

test('only problems that still matter are shown', () => {
  const job = (id, status, video_id, more) => ({ id, status, video_id, language: 'tr', detail: 'short', finished_at: 't1', ...more })
  const list = [
    job(6, 'done', 'a'), job(5, 'failed', 'a'), // tried again with success
    job(4, 'interrupted', 'b'), job(3, 'cancelled', 'c'), job(2, 'failed', 'd'),
    job(1, 'failed', 'a', { language: 'en' }),
  ]
  const ids = (dismissed) => openProblems(list, dismissed).map((j) => j.id)
  assert.deepEqual(ids([]), [4, 2, 1])
  assert.deepEqual(ids([endKey(list[4])]), [4, 1])
  assert.deepEqual(ids(['2@t0']), [4, 2, 1]) // it failed again after a retry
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

test('exported files keep their names', () => {
  assert.equal(fileName("attachment; filename*=utf-8''I%C5%9F%C4%B1k%20h%C4%B1z%C4%B1.docx", 'x'), 'Işık hızı.docx')
  assert.equal(fileName('attachment; filename="My notes.pdf"', 'x'), 'My notes.pdf')
  assert.equal(fileName('attachment; filename=a.pdf', 'x'), 'a.pdf')
  assert.equal(fileName(null, 'notes.pdf'), 'notes.pdf')
  assert.equal(obsidianLink('E:\\a b\\ı&#.md'), 'obsidian://open?path=E%3A%5Ca%20b%5C%C4%B1%26%23.md')
})
