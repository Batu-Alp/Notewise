import { fileName } from './export.js'

const TIMEOUT_MS = 10_000
const EXPORT_TIMEOUT_MS = 130_000 // the server gives up after two minutes

export class ApiError extends Error {
  constructor(code, message = '', status = 0) {
    super(message)
    this.code = code
    this.status = status
  }
}

/**
 * Turns an error response into an ApiError. A 5xx answer that is not in the
 * API's format comes from a proxy whose server is gone.
 */
export function toApiError(status, body) {
  try {
    const { code, message } = JSON.parse(body).error
    if (code) return new ApiError(code, message, status)
  } catch {
    // Not in the API's format.
  }
  return new ApiError(status >= 500 ? 'offline' : 'unexpected', `HTTP ${status}`, status)
}

const send = (method, path, body, timeout = TIMEOUT_MS) => fetch(`/api${path}`, {
  method,
  headers: body ? { 'Content-Type': 'application/json' } : undefined,
  body: body && JSON.stringify(body),
  signal: AbortSignal.timeout(timeout),
})

async function request(method, path, body) {
  let status, ok, text
  try {
    const response = await send(method, path, body)
    ;({ status, ok } = response)
    text = await response.text()
  } catch {
    throw new ApiError('offline')
  }
  if (!ok) throw toApiError(status, text)
  if (status === 204) return null
  try {
    return JSON.parse(text)
  } catch {
    throw new ApiError('unexpected', `HTTP ${status}`, status)
  }
}

async function exportNote(id, format) {
  let response, content
  try {
    response = await send('POST', `/notes/${id}/export`, { format }, EXPORT_TIMEOUT_MS)
    content = await (response.ok ? response.blob() : response.text())
  } catch {
    throw new ApiError('offline')
  }
  if (!response.ok) throw toApiError(response.status, content)
  return { blob: content, name: fileName(response.headers.get('Content-Disposition'), `notes.${format}`) }
}

export const api = {
  settings: () => request('GET', '/settings'),
  usage: () => request('GET', '/usage'),
  jobs: async () => (await request('GET', '/jobs')).jobs,
  createJob: (job) => request('POST', '/jobs', job),
  cancelJob: (id) => request('POST', `/jobs/${id}/cancel`),
  retryJob: (id) => request('POST', `/jobs/${id}/retry`),
  notes: async () => (await request('GET', '/notes')).notes,
  searchNotes: async (query) => (await request('GET', `/notes/search?${new URLSearchParams({ q: query })}`)).matches,
  note: (id) => request('GET', `/notes/${id}`),
  pinNote: (id, pinned) => request(pinned ? 'PUT' : 'DELETE', `/notes/${id}/pin`),
  deleteNote: (id) => request('DELETE', `/notes/${id}`),
  exportNote,
  saveToObsidian: (id) => request('POST', `/notes/${id}/obsidian`),
  listening: (id) => request('GET', `/notes/${id}/listening`),
  startListening: (id) => request('POST', `/notes/${id}/listening`),
  cancelListening: (id) => request('POST', `/notes/${id}/listening/cancel`),
}

/** Uploads a video. fetch() cannot report upload progress, XMLHttpRequest can. */
export function uploadVideo({ file, language, detail }, onProgress) {
  const form = new FormData()
  // The server reads the parts in order and needs these before the file.
  form.append('language', language)
  form.append('detail', detail)
  form.append('file', file)

  const xhr = new XMLHttpRequest()
  const done = new Promise((resolve, reject) => {
    xhr.upload.onprogress = (e) => onProgress(e.loaded, e.total)
    xhr.onload = () => {
      if (xhr.status !== 201) return reject(toApiError(xhr.status, xhr.responseText))
      try {
        resolve(JSON.parse(xhr.responseText))
      } catch {
        reject(new ApiError('unexpected', `HTTP ${xhr.status}`, xhr.status))
      }
    }
    // A server that refuses a large file early closes the connection, which
    // looks the same as a server that has stopped.
    xhr.onerror = () => reject(new ApiError('upload_failed'))
    xhr.onabort = () => reject(new ApiError('aborted'))
  })
  xhr.open('POST', '/api/jobs/file')
  xhr.send(form)
  return { done, abort: () => xhr.abort() }
}
