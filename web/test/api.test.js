import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'
import { createMock } from '../dev/mock.js'
import { api, toApiError } from '../src/lib/api.js'

// The client is tested against the mock server, with relative paths as in a browser.
const realFetch = globalThis.fetch
let server
let base

before(async () => {
  server = createMock({ tickMs: 5 })
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve))
  base = `http://127.0.0.1:${server.address().port}`
  globalThis.fetch = (path, options) => realFetch(base + path, options)
})
after(() => {
  globalThis.fetch = realFetch
  server.close()
})

const job = (id) => ({ url: `https://youtu.be/${id}`, language: 'tr', detail: 'normal' })
async function ended(id) {
  for (;;) {
    const found = (await api.jobs()).find((j) => j.id === id)
    if (!['queued', 'running'].includes(found.status)) return found
    await new Promise((resolve) => setTimeout(resolve, 5))
  }
}

test('error bodies', () => {
  const known = toApiError(400, '{"error":{"code":"invalid_link","message":"no"}}')
  assert.deepEqual([known.code, known.message, known.status], ['invalid_link', 'no', 400])
  assert.equal(toApiError(502, '').code, 'offline')
  assert.equal(toApiError(500, '<html>').code, 'offline')
  assert.equal(toApiError(404, 'null').code, 'unexpected')
  assert.equal(toApiError(400, '{"error":{}}').code, 'unexpected')
})

test('a job runs, makes a note, and the note can be deleted', async () => {
  const created = await api.createJob(job('aaaaaaaaaaa'))
  assert.equal(created.status, 'queued')
  await assert.rejects(api.createJob(job('aaaaaaaaaaa')), { code: 'duplicate' })
  const done = await ended(created.id)
  assert.equal(done.status, 'done')
  assert.match((await api.note(done.note_id)).markdown, /^# /)
  const { blob, name } = await api.exportNote(done.note_id, 'pdf')
  assert.equal(await blob.text(), 'sample')
  assert.match(name, /\.pdf$/)
  await assert.rejects(api.exportNote(done.note_id, 'exe'), { code: 'invalid_request' })
  assert.match((await api.saveToObsidian(done.note_id)).path, /\.md$/)
  assert.equal(await api.deleteNote(done.note_id), null)
  await assert.rejects(api.note(done.note_id), { code: 'not_found', status: 404 })
  assert.equal((await ended(created.id)).note_id, null)
})

test('a pinned note comes first', async () => {
  const last = (await api.notes()).at(-1)
  assert.equal(last.pinned, false)
  await api.pinNote(last.id, true)
  const [first] = await api.notes()
  assert.deepEqual([first.id, first.pinned], [last.id, true])
  await api.pinNote(last.id, false)
  assert.equal((await api.notes()).at(-1).id, last.id)
  await assert.rejects(api.pinNote(999, true), { code: 'not_found' })
})

test('notes are searched', async () => {
  const [note] = await api.notes()
  const matches = await api.searchNotes(note.title)
  assert.ok(matches.some((m) => m.id === note.id && typeof m.excerpt === 'string'))
  assert.deepEqual(await api.searchNotes('a&q=b#%'), [])
  await assert.rejects(api.searchNotes(' '), { code: 'invalid_request' })
})

test('the spoken version of a note', async () => {
  const { id } = (await api.notes()).find((n) => n.language === 'tr')
  assert.equal((await api.listening(id)).status, 'none')
  await assert.rejects(api.cancelListening(id), { code: 'invalid_state' })
  assert.equal((await api.startListening(id)).status, 'queued')
  assert.equal((await api.cancelListening(id)).status, 'none')
  await api.startListening(id)
  let spoken
  do spoken = await api.listening(id)
  while (!['done', 'failed'].includes(spoken.status))
  assert.notEqual(spoken.script, '')
  assert.equal((await fetch(spoken.audio_url)).status, 200)
})

test('failure, retry and cancel', async () => {
  const { id } = await api.createJob(job('failfailfai'))
  assert.equal((await ended(id)).status, 'failed')
  await assert.rejects(api.cancelJob(id), { code: 'invalid_state' })
  assert.equal((await api.retryJob(id)).status, 'queued')
  await api.cancelJob(id)
  assert.equal((await ended(id)).status, 'cancelled')
})

test('a bad link', async () => {
  await assert.rejects(api.createJob({ url: 'https://example.com', language: 'tr', detail: 'normal' }), { code: 'invalid_link' })
})

test('the mock is as strict as the contract', async () => {
  const post = (path, options) => realFetch(base + path, { method: 'POST', ...options }).then((r) => r.status)
  const form = (...names) => {
    const data = new FormData()
    for (const name of names) data.append(name, name === 'file' ? new File(['x'], 'ders.mp4') : 'tr')
    return data
  }
  assert.equal(await post('/api/jobs', { body: '{}', headers: { 'Content-Type': 'application/json', Origin: 'http://evil.example' } }), 403)
  assert.equal(await post('/api/jobs', { body: '{}' }), 415)
  assert.equal(await post('/api/jobs/file', { body: form('file', 'language') }), 400)
  assert.equal(await post('/api/jobs/file', { body: form('language', 'file') }), 201)
})

test('a server that is gone', async () => {
  const fetchNow = globalThis.fetch
  globalThis.fetch = () => Promise.reject(new TypeError('fetch failed'))
  await assert.rejects(api.jobs(), { code: 'offline' })
  globalThis.fetch = fetchNow
})
