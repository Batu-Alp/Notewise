export const isLanguageCode = (code) => /^[a-z]{2,3}$/.test(code)

/** The last choice where it is still valid, otherwise the server's defaults. */
export function initialChoice(saved, settings) {
  return {
    language: isLanguageCode(saved?.language) ? saved.language : settings.language,
    detail: settings.details.includes(saved?.detail) ? saved.detail : settings.detail,
  }
}

export function load(key) {
  try {
    return JSON.parse(localStorage.getItem(`notewise.${key}`))
  } catch {
    return null
  }
}

export function save(key, value) {
  try {
    localStorage.setItem(`notewise.${key}`, JSON.stringify(value))
  } catch {
    // Storage can be blocked. The choice is then only kept until reload.
  }
}
