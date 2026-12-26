import { languageName } from './format.js'

const CODES = ['tr', 'en', 'de', 'fr', 'es', 'it', 'pt', 'nl', 'pl', 'ru', 'uk', 'ar', 'fa', 'az', 'hi', 'zh', 'ja', 'ko']
const FIRST = 2 // these stay at the top

/** The languages to choose from, by name. current is added if it is missing. */
export function languageOptions(lang, current) {
  const codes = !current || CODES.includes(current) ? CODES : [...CODES, current]
  const options = codes.map((code) => ({ value: code, label: languageName(code, lang) }))
  const rest = options.slice(FIRST).sort((a, b) => a.label.localeCompare(b.label, lang))
  return [...options.slice(0, FIRST), ...rest]
}
