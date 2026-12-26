/** Formats seconds like the notes do: 3:43 or 1:02:03. */
export function clock(seconds) {
  const s = Math.max(0, Math.floor(seconds))
  const pad = (n) => String(n).padStart(2, '0')
  const hours = Math.floor(s / 3600)
  const minutes = Math.floor(s / 60) % 60
  return hours ? `${hours}:${pad(minutes)}:${pad(s % 60)}` : `${minutes}:${pad(s % 60)}`
}

/** Seconds a job has run, or null when it never started. */
export function elapsed(job, now) {
  if (!job.started_at) return null
  const end = job.finished_at ? Date.parse(job.finished_at) : now
  return Math.max(0, (end - Date.parse(job.started_at)) / 1000)
}

export function usd(amount, lang, digits = 2) {
  return new Intl.NumberFormat(lang, {
    style: 'currency', currency: 'USD', currencyDisplay: 'narrowSymbol',
    minimumFractionDigits: 2, maximumFractionDigits: digits,
  }).format(amount)
}

export function fileSize(bytes, lang) {
  const units = ['KB', 'MB', 'GB']
  let value = bytes / 1024
  let i = 0
  while (value >= 1000 && i < units.length - 1) {
    value /= 1024
    i++
  }
  return `${new Intl.NumberFormat(lang, { maximumFractionDigits: value < 10 ? 1 : 0 }).format(value)} ${units[i]}`
}

/** The name of a language, or its code when the browser does not know it. */
export function languageName(code, lang) {
  try {
    return new Intl.DisplayNames([lang], { type: 'language' }).of(code)
  } catch {
    return code
  }
}

/** 40 becomes "%40" in Turkish and "40%" in English. */
export function percent(value, lang) {
  return new Intl.NumberFormat(lang, { style: 'percent' }).format(value / 100)
}
