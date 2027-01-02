import { computed, reactive } from 'vue'
import { api, uploadVideo } from './lib/api.js'
import { endKey, isActive, openProblems, takeEnded } from './lib/jobs.js'
import { byPinAndDate } from './lib/order.js'
import { createPoller } from './lib/polling.js'
import { load, save } from './lib/prefs.js'

export const state = reactive({
  settings: null,
  usage: null,
  notes: null, // null until loaded
  notesError: null,
  jobs: null,
  connectionError: null, // why the last poll failed
  finished: [], // jobs that ended while the page was open
  upload: null, // {name, loaded, total}
  uploadError: null,
  dismissed: load('dismissed') ?? [], // problems that the user has closed
})

export const problems = computed(() => openProblems(state.jobs ?? [], state.dismissed))

export const hasActiveJob = computed(() => state.jobs?.some(isActive) ?? false)

const watched = new Set()
let abortUpload = null

const poller = createPoller({
  poll: pollJobs,
  state: () => ({
    visible: !document.hidden,
    offline: state.connectionError !== null,
    active: hasActiveJob.value,
  }),
})

async function pollJobs() {
  try {
    const jobs = await api.jobs()
    state.jobs = jobs
    if (state.connectionError) {
      state.connectionError = null
      loadRest()
    }
    const ended = takeEnded(watched, jobs).filter((j) => j.note_id !== null || j.status === 'failed')
    if (ended.length) {
      state.finished.push(...ended)
      loadNotes()
      loadUsage()
    }
  } catch (error) {
    state.connectionError = error
  }
}

async function loadNotes() {
  try {
    state.notes = await api.notes()
    state.notesError = null
  } catch (error) {
    state.notesError = error
  }
}

// These two are extras: without them the page still works, and a server that
// is gone is already reported by the poll.
export async function loadUsage() {
  state.usage = await api.usage().catch(() => state.usage)
}
async function loadSettings() {
  state.settings = await api.settings().catch(() => state.settings)
}

export function loadRest() {
  loadSettings()
  loadNotes()
  loadUsage()
}

export function start() {
  poller.now()
  loadRest()
  // Nothing polls while no job is active. Coming back to the page is when a
  // restarted server or a corrected .env has to show.
  const refresh = () => {
    if (document.hidden) return
    poller.now()
    loadRest()
  }
  document.addEventListener('visibilitychange', refresh)
  window.addEventListener('focus', refresh)
  window.addEventListener('beforeunload', (event) => {
    if (state.upload) event.preventDefault()
  })
}

/** Shows a job that the server just returned without waiting for the next poll. */
function putJob(job) {
  const jobs = state.jobs ?? []
  const known = jobs.some((j) => j.id === job.id)
  state.jobs = known ? jobs.map((j) => (j.id === job.id ? job : j)) : [job, ...jobs]
  if (isActive(job)) {
    watched.add(job.id)
    state.finished = state.finished.filter((j) => j.id !== job.id)
  }
  poller.now()
}

/** Checks the connection when a request could not reach the server. */
async function checked(promise) {
  try {
    return await promise
  } catch (error) {
    if (error.code === 'offline' || error.code === 'upload_failed') poller.now()
    throw error
  }
}

export async function createJob(job) {
  putJob(await checked(api.createJob(job)))
}

export async function cancelJob(id) {
  putJob(await checked(api.cancelJob(id)))
}

export async function retryJob(id) {
  putJob(await checked(api.retryJob(id)))
}

export async function createFileJob({ file, language, detail }) {
  state.uploadError = null
  state.upload = { name: file.name, loaded: 0, total: file.size }
  const upload = uploadVideo({ file, language, detail }, (loaded, total) => {
    Object.assign(state.upload, { loaded, total })
  })
  abortUpload = upload.abort
  try {
    putJob(await checked(upload.done))
  } catch (error) {
    if (error.code !== 'aborted') state.uploadError = error
    throw error
  } finally {
    state.upload = null
    abortUpload = null
  }
}

export function cancelUpload() {
  abortUpload?.()
}

export async function pinNote(id, pinned) {
  await checked(api.pinNote(id, pinned))
  const note = state.notes?.find((n) => n.id === id)
  if (!note) return
  note.pinned = pinned
  state.notes.sort(byPinAndDate) // in place, so that a search is not started again
}

export async function deleteNote(id) {
  await checked(api.deleteNote(id))
  state.notes = state.notes?.filter((note) => note.id !== id) ?? null
  state.finished = state.finished.filter((job) => job.note_id !== id)
  poller.now() // its job now has no note
}

export const searchNotes = (query) => checked(api.searchNotes(query))
export const getNote = (id) => checked(api.note(id))
export const exportNote = (id, format) => checked(api.exportNote(id, format))
export const saveToObsidian = (id) => checked(api.saveToObsidian(id))
export const getListening = (id) => checked(api.listening(id))
export const startListening = (id) => checked(api.startListening(id))
export const cancelListening = (id) => checked(api.cancelListening(id))

export function dismissFinished(id) {
  state.finished = state.finished.filter((job) => job.id !== id)
}

export function dismissProblem(job) {
  state.dismissed = [...state.dismissed, endKey(job)].slice(-100)
  save('dismissed', state.dismissed)
}
