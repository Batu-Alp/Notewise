// Records docs/demo.gif from the mock server. Run "npm run build" first.
//
//   npm run demo
//
// EDGE and FFMPEG change the programs.
import { spawn, spawnSync } from 'node:child_process'
import { mkdtemp, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { createMock } from './mock.js'

const EDGE = process.env.EDGE || 'C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe'
const FFMPEG = process.env.FFMPEG || 'ffmpeg'
const DOCS = fileURLToPath(new URL('../../docs/', import.meta.url))
const SIZE = { width: 1120, height: 700 }

const ID = 'mockQueue01'
const at = (clock) => {
  const [minutes, seconds] = clock.split(':').map(Number)
  return `([${clock}](https://www.youtube.com/watch?v=${ID}&t=${minutes * 60 + seconds}s))`
}
const markdown = `# Why do queues fill up?

**Source:** [Sample Channel](https://www.youtube.com/watch?v=${ID}) (18:24)  
**Transcript:** human subtitles (en)

## Summary

The video shows how a queue grows when its workers cannot keep up, and how users feel that as delay. Its main point: a queue does not solve a capacity problem, it only postpones it.

## What is a queue for? ${at('0:42')}

The speaker compares a queue to the order rail in a restaurant. The waiter hangs up the order and moves on, and the kitchen works at its own pace.

- The request is separated from the work, so the API answers quickly.
- Short peaks are absorbed. If 200 requests arrive per second and 150 are handled, the rest waits. ${at('2:15')}
- If the peak does not end, the queue grows forever.

Note: Backpressure means that the receiver tells the sender to slow down.

## Adding workers ${at('5:30')}

More workers are not always the answer. If all of them write to the same database, the bottleneck moves there.

| Method | When it helps | Its price |
|---|---|---|
| Add workers | The work needs CPU | More machines |
| Batch the work | Many small writes | Each job waits longer |
| Reject requests | Capacity is really used up | Users see an error |

## Key terms

- **Dead letter queue**: where jobs go that fail again and again

## Things to try

- Measure the age of the oldest job in your own project.
`

const card = (id, video_id, title, channel, duration, language = 'en') => ({
  id, video_id, source: 'youtube', url: '', title, channel, duration, language, detail: 'normal',
  transcript: 'whisper', model: 'claude-haiku-5-5', input_tokens: 8000, output_tokens: 4000, cost_usd: 0.003,
  path: `data\\notes\\notes-${id}.md`, created_at: `2026-12-2${id}T10:00:00Z`, markdown: '# x\n',
})

const demo = {
  notes: [
    card(3, 'mockIndexes', 'Index\'ler sorguyu nasıl hızlandırır?', 'Örnek Kanal', 1433, 'tr'),
    card(2, 'mockFlame77', 'Reading a flame graph', 'Sample Channel', 912),
    card(1, 'mockTLSzzzz', 'What happens during a TLS handshake', 'Sample Talks', 2710),
  ],
  result: { title: 'Why do queues fill up?', channel: 'Sample Channel', transcript: 'human subtitles', markdown },
  script: 'This video is about queues, and why they fill up.\n\nThe speaker compares a queue to the order rail in a restaurant.',
}

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms))

/** Starts Edge without a window and returns a function that sends commands to its page. */
async function openEdge(profile) {
  const edge = spawn(EDGE, ['--headless=new', '--remote-debugging-port=0', `--user-data-dir=${profile}`,
    '--no-first-run', '--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE 127.0.0.1', 'about:blank'], { stdio: ['ignore', 'ignore', 'pipe'] })
  const address = await new Promise((resolve, reject) => {
    let log = ''
    edge.on('error', reject)
    edge.on('exit', () => reject(new Error(`Edge stopped: ${log}`)))
    edge.stderr.on('data', (data) => {
      log += data
      const found = /ws:\/\/(127\.0\.0\.1:\d+)/.exec(log)
      if (found) resolve(found[1])
    })
  })
  const page = (await (await fetch(`http://${address}/json`)).json()).find((target) => target.type === 'page')
  const socket = new WebSocket(page.webSocketDebuggerUrl)
  await new Promise((resolve, reject) => Object.assign(socket, { onopen: resolve, onerror: reject }))
  const waiting = new Map()
  let last = 0
  socket.onmessage = ({ data }) => {
    const { id, result, error } = JSON.parse(data)
    if (id) waiting.get(id)(error ? Promise.reject(new Error(error.message)) : result)
  }
  const send = (method, params = {}) => new Promise((resolve) => {
    waiting.set(++last, resolve)
    socket.send(JSON.stringify({ id: last, method, params }))
  })
  return { edge, send }
}

const server = createMock({ demo, tickMs: 250 })
await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve))
const url = `http://127.0.0.1:${server.address().port}/`
const work = await mkdtemp(join(tmpdir(), 'notewise-demo-'))
const { edge, send } = await openEdge(join(work, 'profile'))

const run = async (expression) => {
  const { result, exceptionDetails } = await send('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true })
  if (exceptionDetails) throw new Error(`${expression}: ${exceptionDetails.exception?.description}`)
  return result.value
}
async function until(expression) {
  for (let i = 0; i < 300; i++) {
    if (await run(expression)) return
    await sleep(50)
  }
  throw new Error(`never happened: ${expression}`)
}
const picture = async () => Buffer.from((await send('Page.captureScreenshot', { format: 'png' })).data, 'base64')

const frames = [] // [file, seconds]
async function frame(seconds) {
  const file = join(work, `${String(frames.length).padStart(3, '0')}.png`)
  await writeFile(file, await picture())
  frames.push([file, seconds])
}

try {
  await send('Emulation.setDeviceMetricsOverride', { ...SIZE, deviceScaleFactor: 1, mobile: false })
  await send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-color-scheme', value: 'light' }] })
  await send('Page.navigate', { url })
  await until("!!document.querySelector('.note-card')")
  await run(`localStorage.setItem('notewise.interface', '"en"'); location.reload()`)
  await until("document.documentElement.lang === 'en' && !!document.querySelector('.note-card')")
  await sleep(400)
  await frame(1.5)

  // Type the link and start.
  await run("document.querySelector('.source input').focus()")
  await send('Input.insertText', { text: `https://www.youtube.com/watch?v=${ID}` })
  await sleep(150)
  await frame(1.2)
  await run("document.querySelector('.source .primary').click()")
  await until("!!document.querySelector('.steps')")
  await run('window.scrollTo(0, 260)')
  for (let i = 0; i < 40 && !(await run("!!document.querySelector('.notice.good')")); i++) {
    await frame(0.2)
    await sleep(130)
  }
  await run('window.scrollTo(0, 0)')
  await sleep(200)
  await frame(1.5)

  // Read the note.
  await run("document.querySelector('.notice.good a, .notice.good button').click()")
  await until("!!document.querySelector('.listen')")
  await run("document.activeElement.blur(); window.scrollTo(0, 0)")
  await sleep(200)
  await frame(1.5)
  for (let y = 60; y <= 720; y += 60) {
    await run(`window.scrollTo(0, ${y})`)
    await frame(0.09)
  }
  await frame(2)

  // Listen to it.
  await run("window.scrollTo(0, 0); document.querySelector('.listen button').click()")
  await until("!!document.querySelector('.listen progress')")
  while (!(await run("!!document.querySelector('.listen audio')"))) {
    await frame(0.25)
    await sleep(200)
  }
  await sleep(600)
  await frame(2.5)

  const list = frames.map(([file, seconds]) => `file '${file.replaceAll('\\', '/')}'\nduration ${seconds}`)
  await writeFile(join(work, 'frames.txt'), `${list.join('\n')}\nfile '${frames.at(-1)[0].replaceAll('\\', '/')}'\n`)
  const made = spawnSync(FFMPEG, ['-v', 'error', '-y', '-f', 'concat', '-safe', '0', '-i', join(work, 'frames.txt'), '-vf',
    'fps=12,scale=900:-1:flags=lanczos,split[a][b];[a]palettegen=max_colors=128[p];[b][p]paletteuse=dither=none:diff_mode=rectangle',
    join(DOCS, 'demo.gif')], { stdio: 'inherit' })
  if (made.status !== 0) throw made.error ?? new Error('ffmpeg failed')
  console.log(`${frames.length} pictures in docs/demo.gif`)
} finally {
  await send('Browser.close').catch(() => {})
  await Promise.race([new Promise((resolve) => edge.on('exit', resolve)), sleep(3000)])
  server.closeAllConnections()
  server.close()
  await rm(work, { recursive: true, force: true, maxRetries: 10, retryDelay: 200 })
}
