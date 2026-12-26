// What the user can change in the settings dialog. It is kept in the browser.
import { reactive, ref, watch, watchEffect } from 'vue'
import { initialChoice, load, save } from './lib/prefs.js'
import { state } from './state.js'

export const THEMES = ['system', 'light', 'dark']

const savedTheme = load('theme')
export const theme = ref(THEMES.includes(savedTheme) ? savedTheme : 'system')
watchEffect(() => {
  document.documentElement.dataset.theme = theme.value
})
watch(theme, (value) => save('theme', value))

/** The language and detail level that a new note starts with. */
export const defaults = reactive({ language: 'tr', detail: 'normal' })

// Only the first answer of the server counts: a later one must not undo a choice.
const stop = watch(() => state.settings, (settings) => {
  if (!settings) return
  Object.assign(defaults, initialChoice(load('choice'), settings))
  queueMicrotask(() => {
    stop()
    watch(defaults, (value) => save('choice', value))
  })
}, { immediate: true })
