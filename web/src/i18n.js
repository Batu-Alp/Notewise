import { ref, watchEffect } from 'vue'
import { load, save } from './lib/prefs.js'
import { messages, translate } from './messages.js'

const saved = load('interface')
export const lang = ref(saved in messages ? saved : 'tr')

watchEffect(() => {
  document.documentElement.lang = lang.value
})

export function setLang(value) {
  lang.value = value
  save('interface', value)
}

export const t = (key, params) => translate(lang.value, key, params) ?? key

export const errorText = (error) =>
  translate(lang.value, `error.${error.code}`, { message: error.message }) ?? error.message

export const detailName = (detail) => translate(lang.value, `detail.${detail}`) ?? detail
