// A stand-in for the Go server that follows docs/api.md, for development and
// tests. It also serves web/dist with a strict CSP when a build exists.
//
//   npm run mock -- [--not-ready] [--slow-upload] [--empty]
//
// PORT changes the port. A link whose video ID contains "fail" ends in an error.
import { readFile } from 'node:fs/promises'
import { createServer } from 'node:http'
import { extname, join, normalize } from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { byPinAndDate } from '../src/lib/order.js'
import { queueMarkdown, sampleJobs, sampleNotes } from './sample.js'

const DIST = fileURLToPath(new URL('../dist/', import.meta.url))
const TYPES = { '.html': 'text/html; charset=utf-8', '.js': 'text/javascript', '.css': 'text/css', '.svg': 'image/svg+xml' }
const CSP = "default-src 'self'; style-src 'self' 'unsafe-inline'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'"
const MAX_UPLOAD = 50 * 1024 * 1024
const DETAILS = ['short', 'normal', 'detailed']
const HOSTS = ['youtu.be', 'youtube.com', 'www.youtube.com', 'm.youtube.com']

class HttpError extends Error {
  constructor(status, code, message) {
    super(message)
    Object.assign(this, { status, code })
  }
}

const invalid = (message) => new HttpError(400, 'invalid_request', message)

/** One entry per tick of a job. */
const STEPS = [
  ['metadata', null], ['metadata', null], ['subtitles', null], ['subtitles', null], ['audio', null], ['audio', null],
  ...Array(5).fill(['loading_model', null]),
  ...[0, 8, 21, 34, 47, 60, 73, 88, 100].map((p) => ['transcribing', p]),
  ['writing', null], ['writing', null], ['writing', null],
]

export function createMock({ notReady = false, slowUpload = false, empty = false, tickMs = 1000, demo = null } = {}) {
  let notes = demo?.notes ?? (empty ? [] : sampleNotes())
  const jobs = empty || demo ? [] : sampleJobs()
  const cancelling = new Set()
  const pinned = new Set()
  const spoken = new Map() // by note
  let step = 0

  const now = () => new Date().toISOString()
  const publicNote = ({ markdown, ...note }) => ({ ...note, pinned: pinned.has(note.id) })
  const settings = {
    language: demo ? 'en' : 'tr', detail: 'normal', details: DETAILS, provider: 'claude', model: 'claude-haiku-5-5',
    ready: !notReady, problem: notReady ? 'ANTHROPIC_API_KEY is empty in .env' : '',
    exports: ['docx', 'pdf', 'obsidian'],
  }

  function end(job, status, fields = {}) {
    Object.assign(job, { status, stage: '', percent: null, finished_at: now(), ...fields })
  }

  function finish(job) {
    if (notReady) return end(job, 'failed', { error: settings.problem })
    if (job.video_id.includes('fail')) return end(job, 'failed', { error: 'whisper: not enough GPU memory' })
    const id = Math.max(0, ...notes.map((n) => n.id)) + 1
    notes.unshift({
      id, video_id: job.video_id, source: job.source,
      url: job.source === 'file' ? '' : `https://www.youtube.com/watch?v=${job.video_id}`,
      title: job.title, channel: job.source === 'file' ? '' : 'Örnek Kanal', duration: 1104,
      language: job.language, detail: job.detail, transcript: 'whisper', model: settings.model,
      input_tokens: 5100, output_tokens: 2050, cost_usd: 0.0019, path: `data\\notes\\notes-${id}.md`,
      created_at: now(), markdown: queueMarkdown, ...demo?.result,
    })
    end(job, 'done', { note_id: id })
  }

  /** Each request during the work moves it one step on. */
  function listening(id, change) {
    const note = find(notes, id)
    const none = { status: 'none', error: '', script: '', audio_url: '' }
    const now = spoken.get(note.id) ?? none
    const working = ['queued', 'writing', 'speaking'].includes(now.status)
    let next = now
    if (change === 'cancel') {
      if (!working) throw new HttpError(409, 'invalid_state', 'the status does not allow this')
      next = { ...now, status: 'none' }
    } else if (change === 'start') {
      if (!working) next = { ...now, error: '', status: 'queued' }
    } else if (now.status === 'queued') {
      next = { ...now, status: now.script ? 'speaking' : 'writing' }
    } else if (now.status === 'writing') {
      if (notReady) next = { ...none, status: 'failed', error: settings.problem }
      else next = { ...now, status: note.language === 'tr' || demo ? 'speaking' : 'done', script: demo?.script ?? 'Bu video, kuyrukları anlatıyor.\n\nKuyruk, işleri sıraya koyar.' }
    } else if (now.status === 'speaking') {
      next = { ...now, status: 'done', audio_url: `/api/notes/${note.id}/listening/audio?v=${Date.now()}` }
    }
    spoken.set(note.id, next)
    return next
  }

  function tick() {
    const running = jobs.find((j) => j.status === 'running')
    if (!running) {
      const next = jobs.findLast((j) => j.status === 'queued')
      if (next) Object.assign(next, { status: 'running', stage: STEPS[0][0], started_at: now() })
      step = 0
      return
    }
    if (cancelling.delete(running.id)) return end(running, 'cancelled')
    step++
    if (step >= STEPS.length) return finish(running)
    const [stage, percent] = STEPS[step]
    Object.assign(running, { stage, percent })
    if (stage === 'subtitles') running.title ||= running.source === 'file' ? running.input : demo?.result.title ?? `Örnek video ${running.id}`
  }

  function addJob({ source, input, video_id, language = settings.language, detail = settings.detail }) {
    checkOptions(language, detail)
    if (jobs.some((j) => ['queued', 'running'].includes(j.status) && j.video_id === video_id && j.language === language && j.detail === detail)) {
      throw new HttpError(409, 'duplicate', 'the same job is already queued or running')
    }
    const job = {
      id: Math.max(0, ...jobs.map((j) => j.id)) + 1, source, input, video_id, title: '', language, detail,
      status: 'queued', stage: '', percent: null, error: '', note_id: null,
      created_at: now(), started_at: null, finished_at: null,
    }
    jobs.unshift(job)
    return job
  }

  async function createLinkJob(req) {
    if (!/^application\/json\b/.test(req.headers['content-type'] ?? '')) {
      throw new HttpError(415, 'unsupported_media_type', 'send application/json')
    }
    let body
    try {
      body = JSON.parse(await read(req, 1 << 16))
    } catch {
      throw invalid('the body is not valid JSON')
    }
    const unknown = Object.keys(body).find((k) => !['url', 'language', 'detail'].includes(k))
    if (unknown) throw invalid(`unknown field "${unknown}"`)
    return addJob({ ...body, source: 'youtube', input: body.url, video_id: videoId(body.url) })
  }

  async function createFileJob(req) {
    const boundary = /^multipart\/form-data;.*boundary=(.+)$/.exec(req.headers['content-type'] ?? '')?.[1]
    if (!boundary) throw new HttpError(415, 'unsupported_media_type', 'send multipart/form-data')
    const body = await read(req, MAX_UPLOAD, slowUpload)
    const fields = {}
    // latin1 keeps one character per byte.
    for (const part of body.toString('latin1').split(`--${boundary}`).slice(1, -1)) {
      const name = / name="([^"]*)"/.exec(part)?.[1]
      if ('file' in fields) throw invalid(`the part "${name}" comes after the file`)
      if (name === 'file') {
        fields.file = Buffer.from(/filename="([^"]*)"/.exec(part)?.[1] ?? '', 'latin1').toString('utf8')
      } else if (name === 'language' || name === 'detail') {
        fields[name] = part.slice(part.indexOf('\r\n\r\n') + 4, -2)
      } else {
        throw invalid(`unknown part "${name}"`)
      }
    }
    if (!fields.file) throw invalid('the part "file" is missing')
    const { file, ...options } = fields
    return addJob({ ...options, source: 'file', input: file, video_id: `file-${file}` })
  }

  function find(list, id) {
    const item = list.find((x) => x.id === Number(id))
    if (!item) throw new HttpError(404, 'not_found', 'not found')
    return item
  }

  async function sendExport(req, res, id) {
    const { format } = JSON.parse(await read(req, 1 << 16))
    if (!['docx', 'pdf'].includes(format)) throw invalid('unknown export format')
    const name = encodeURIComponent(`${find(notes, id).title}.${format}`)
    res.writeHead(200, { 'Content-Type': 'application/octet-stream', 'Content-Disposition': `attachment; filename*=utf-8''${name}` })
    res.end('sample')
  }

  async function route(req, path, query) {
    const [, name, id, ...rest] = path.split('/')
    const action = rest.join('/')
    switch (`${req.method} ${name}${id === undefined ? '' : id === 'file' ? '/file' : '/id'}${action ? `/${action}` : ''}`) {
      case 'GET settings': return [200, settings]
      case 'GET usage': {
        const sum = (key) => notes.reduce((total, note) => total + note[key], 0)
        return [200, { month: now().slice(0, 7), calls: notes.length, input_tokens: sum('input_tokens'), output_tokens: sum('output_tokens'), cost_usd: sum('cost_usd') + 1.2, limit_usd: 5 }]
      }
      case 'GET jobs': return [200, { jobs: jobs.slice(0, 100) }]
      case 'GET jobs/id': return [200, find(jobs, id)]
      case 'POST jobs': return [201, await createLinkJob(req)]
      case 'POST jobs/file': return [201, await createFileJob(req)]
      case 'POST jobs/id/cancel': {
        const job = find(jobs, id)
        if (job.status === 'queued') end(job, 'cancelled')
        else if (job.status === 'running') cancelling.add(job.id)
        else throw new HttpError(409, 'invalid_state', "the job's status does not allow this")
        return [202, job]
      }
      case 'POST jobs/id/retry': {
        const job = find(jobs, id)
        if (!['failed', 'cancelled', 'interrupted'].includes(job.status)) {
          throw new HttpError(409, 'invalid_state', "the job's status does not allow this")
        }
        Object.assign(job, { status: 'queued', error: '', started_at: null, finished_at: null })
        return [202, job]
      }
      case 'GET notes': return [200, { notes: notes.map(publicNote).sort(byPinAndDate) }]
      case 'GET notes/id': {
        if (id !== 'search') return [200, { ...find(notes, id), pinned: pinned.has(Number(id)) }]
        const words = (query.get('q') ?? '').toLowerCase().split(/\s+/).filter(Boolean)
        if (!words.length) throw new HttpError(400, 'invalid_request', 'q must have at least one word')
        const has = (text) => words.every((word) => text.toLowerCase().includes(word))
        return [200, { matches: notes.filter((n) => has(`${n.title} ${n.channel} ${n.markdown}`))
          .map((n) => ({ id: n.id, excerpt: n.markdown.split('\n').slice(1).find(has) ?? '' })) }]
      }
      case 'POST notes/id/obsidian': return [200, { path: `C:\\vault\\${find(notes, id).title}.md` }]
      case 'GET notes/id/listening': return [200, listening(id)]
      case 'POST notes/id/listening': return [202, listening(id, 'start')]
      case 'POST notes/id/listening/cancel': return [202, listening(id, 'cancel')]
      case 'PUT notes/id/pin': return pinned.add(find(notes, id).id), [204]
      case 'DELETE notes/id/pin': return pinned.delete(find(notes, id).id), [204]
      case 'DELETE notes/id': {
        const note = find(notes, id)
        notes = notes.filter((n) => n !== note)
        for (const job of jobs) if (job.note_id === note.id) job.note_id = null
        return [204]
      }
      default: throw new HttpError(404, 'not_found', 'not found')
    }
  }

  const server = createServer(async (req, res) => {
    const { port } = server.address()
    const hosts = [`127.0.0.1:${port}`, `localhost:${port}`]
    const { pathname, searchParams } = new URL(req.url, 'http://localhost')
    const sendJSON = (status, body) => {
      res.writeHead(status, body && { 'Content-Type': 'application/json' })
      res.end(body && JSON.stringify(body))
    }
    try {
      const { host, origin } = req.headers
      if (!hosts.includes(host)) throw new HttpError(403, 'forbidden', 'unknown host')
      if (req.method !== 'GET' && origin && !hosts.includes(origin.replace('http://', ''))) {
        throw new HttpError(403, 'forbidden', 'request from another origin')
      }
      const video = /^\/api\/videos\/([\w-]{11})\/thumbnail$/.exec(pathname)?.[1]
      if (video) return sendPicture(res, video)
      const exported = /^\/api\/notes\/(\d+)\/export$/.exec(pathname)?.[1]
      if (exported && req.method === 'POST') return await sendExport(req, res, exported)
      if (/^\/api\/notes\/\d+\/listening\/audio$/.test(pathname)) return sendAudio(res, demo ? 312 : 2)
      if (pathname.startsWith('/api/')) return sendJSON(...await route(req, pathname.slice(4), searchParams))
      await sendFile(res, pathname)
    } catch (error) {
      if (!error.status) console.error(error)
      sendJSON(error.status ?? 500, {
        error: { code: error.code ?? 'internal', message: error.status ? error.message : 'internal error' },
      })
    }
  })
  const timer = setInterval(tick, tickMs)
  server.on('close', () => clearInterval(timer))
  return server
}

function checkOptions(language, detail) {
  if (!/^[a-z]{2,3}$/.test(language)) throw invalid('bad language')
  if (!DETAILS.includes(detail)) throw invalid('bad detail level')
}

function videoId(link) {
  try {
    const url = new URL(link.includes('://') ? link : `https://${link}`)
    const id = url.hostname === 'youtu.be' ? url.pathname.slice(1) : url.searchParams.get('v')
    if (HOSTS.includes(url.hostname) && /^[\w-]{11}$/.test(id)) return id
  } catch {
    // Not a URL.
  }
  throw new HttpError(400, 'invalid_link', 'this is not a YouTube video link')
}

async function read(req, limit, slow = false) {
  const chunks = []
  let size = 0
  for await (const chunk of req) {
    size += chunk.length
    if (size <= limit) chunks.push(chunk)
    if (slow) await new Promise((resolve) => setTimeout(resolve, 30))
  }
  if (size > limit) throw new HttpError(413, 'too_large', 'the file is too large')
  return Buffer.concat(chunks)
}

// The real server sends a JPEG. One sample has no picture.
function sendPicture(res, id) {
  if (id === 'mockUnsafe1') throw new HttpError(404, 'not_found', 'the picture is not available')
  const hue = [...id].reduce((sum, c) => sum + c.charCodeAt(0) * 7, 0) % 360
  res.writeHead(200, { 'Content-Type': 'image/svg+xml' })
  res.end(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 320 180"><rect width="320" height="180" fill="hsl(${hue} 45% 45%)"/></svg>`)
}

// The real server sends an MP3. This is a quiet tone as WAV.
function sendAudio(res, seconds) {
  const rate = 8000
  const samples = Uint8Array.from({ length: rate * seconds }, (_, i) => 128 + 20 * Math.sin((i / rate) * 440 * 2 * Math.PI))
  const head = Buffer.alloc(44)
  head.write('RIFF', 0)
  head.writeUInt32LE(36 + samples.length, 4)
  head.write('WAVEfmt ', 8)
  head.writeUInt32LE(16, 16)
  head.writeUInt16LE(1, 20) // PCM
  head.writeUInt16LE(1, 22) // mono
  head.writeUInt32LE(rate, 24)
  head.writeUInt32LE(rate, 28)
  head.writeUInt16LE(1, 32)
  head.writeUInt16LE(8, 34)
  head.write('data', 36)
  head.writeUInt32LE(samples.length, 40)
  res.writeHead(200, { 'Content-Type': 'audio/wav', 'Content-Length': 44 + samples.length })
  res.end(Buffer.concat([head, samples]))
}

async function sendFile(res, pathname) {
  const file = normalize(join(DIST, pathname === '/' ? 'index.html' : pathname))
  let body
  try {
    if (!file.startsWith(DIST)) throw new Error('outside dist')
    body = await readFile(file)
  } catch {
    throw new HttpError(404, 'not_found', 'not found (run "npm run build" to serve the app)')
  }
  res.writeHead(200, { 'Content-Type': TYPES[extname(file)] ?? 'application/octet-stream', 'Content-Security-Policy': CSP, 'X-Content-Type-Options': 'nosniff' })
  res.end(body)
}

if (import.meta.url === pathToFileURL(process.argv[1]).href) {
  const has = (flag) => process.argv.includes(flag)
  const server = createMock({ notReady: has('--not-ready'), slowUpload: has('--slow-upload'), empty: has('--empty') })
  server.listen(Number(process.env.PORT) || 8765, '127.0.0.1', () => {
    console.log(`Mock API on http://127.0.0.1:${server.address().port}`)
  })
}
