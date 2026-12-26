<script setup>
import { computed, reactive, ref, watch } from 'vue'
import { detailName, errorText, lang, t } from '../i18n.js'
import { fileSize, languageName } from '../lib/format.js'
import { hasFiles } from '../lib/drop.js'
import { initialChoice, isLanguageCode, load, save } from '../lib/prefs.js'
import { translate } from '../messages.js'
import { createFileJob, createJob, state } from '../state.js'

const COMMON = ['tr', 'en']

const url = ref('')
const file = ref(null)
const choice = reactive({ language: 'tr', detail: 'normal' })
const otherLanguage = ref(false)
const submitting = ref(false)
const problem = ref('')
const dragging = ref(false)
const fileInput = ref(null)

const details = computed(() => state.settings?.details ?? ['short', 'normal', 'detailed'])
const code = computed(() => choice.language.trim().toLowerCase())
const codeName = computed(() => {
  const name = isLanguageCode(code.value) ? languageName(code.value, lang.value) : ''
  return name === code.value ? '' : name
})

// Only the first settings count: a later reload must not undo a choice.
const stop = watch(() => state.settings, (settings) => {
  if (!settings) return
  Object.assign(choice, initialChoice(load('choice'), settings))
  otherLanguage.value = !COMMON.includes(choice.language)
  queueMicrotask(() => stop())
}, { immediate: true })

const selected = computed({
  get: () => (otherLanguage.value ? 'other' : choice.language),
  set(value) {
    otherLanguage.value = value === 'other'
    choice.language = otherLanguage.value ? '' : value
  },
})

function takeFile(files) {
  if (!files?.length) return
  file.value = files[0]
  problem.value = ''
}

function onPick(event) {
  takeFile(event.target.files)
  event.target.value = '' // so that the same file can be chosen again
}

// Links and text can still be dropped into the link field.
function onDragOver(event) {
  if (!hasFiles(event)) return
  event.preventDefault()
  dragging.value = true
}

function onDrop(event) {
  if (!hasFiles(event)) return
  event.preventDefault()
  dragging.value = false
  takeFile(event.dataTransfer.files)
}

function onDragLeave(event) {
  if (!event.currentTarget.contains(event.relatedTarget)) dragging.value = false
}

async function submit() {
  problem.value = ''
  if (!file.value && !url.value.trim()) problem.value = t('start.empty')
  else if (!isLanguageCode(code.value)) problem.value = t('start.badCode')
  else if (file.value && state.upload) problem.value = t('start.uploadBusy')
  if (problem.value) return

  const options = { language: code.value, detail: choice.detail }
  save('choice', options)
  if (file.value) return submitFile(options)

  submitting.value = true
  try {
    await createJob({ url: url.value.trim(), ...options })
    url.value = ''
  } catch (error) {
    problem.value = errorText(error)
  } finally {
    submitting.value = false
  }
}

// The upload has its own row under Jobs, so the form is free for the next video.
async function submitFile(options) {
  const sent = file.value
  file.value = null
  try {
    await createFileJob({ file: sent, ...options })
  } catch (error) {
    file.value ??= sent
    if (error.code !== 'aborted') problem.value = errorText(error)
  }
}
</script>

<template>
  <form
    class="start"
    :class="{ dragging }"
    novalidate
    @submit.prevent="submit"
    @dragover="onDragOver"
    @dragleave="onDragLeave"
    @drop="onDrop"
  >
    <h1>{{ t('start.title') }}</h1>

    <div v-if="state.settings && !state.settings.ready" class="notice warning">
      <strong>{{ t('start.notReady') }}</strong>
      <p lang="en"><code>{{ state.settings.problem }}</code></p>
      <p>{{ t('start.notReadyHint') }}</p>
    </div>

    <div v-if="file" class="field">
      <span class="label">{{ t('start.file') }}</span>
      <div class="chosen">
        <span class="name">{{ file.name }}</span>
        <span class="quiet">{{ fileSize(file.size, lang) }}</span>
        <button type="button" @click="file = null">{{ t('start.removeFile') }}</button>
      </div>
    </div>
    <div v-else class="field">
      <label for="url">{{ t('start.link') }}</label>
      <input
        id="url"
        v-model="url"
        type="url"
        autocomplete="off"
        spellcheck="false"
        :placeholder="t('start.linkPlaceholder')"
        :aria-describedby="problem ? 'start-problem' : undefined"
      >
      <p class="alternative">
        {{ t('start.or') }}
        <button type="button" @click="fileInput.click()">{{ t('start.chooseFile') }}</button>
        <span class="quiet">{{ t(dragging ? 'start.dropNow' : 'start.drop') }}</span>
      </p>
    </div>
    <input ref="fileInput" type="file" accept="video/*,.mkv" hidden @change="onPick">

    <div class="options">
      <div class="field">
        <label for="language">{{ t('start.language') }}</label>
        <select id="language" v-model="selected">
          <option v-for="c in COMMON" :key="c" :value="c">{{ languageName(c, lang) }}</option>
          <option value="other">{{ t('start.otherLanguage') }}</option>
        </select>
        <div v-if="otherLanguage" class="code">
          <label for="code">{{ t('start.code') }}</label>
          <input
            id="code" v-model="choice.language" maxlength="3" autocomplete="off"
            autocapitalize="none" spellcheck="false" aria-describedby="code-hint"
          >
          <p id="code-hint" class="quiet">{{ codeName || t('start.codeHint') }}</p>
        </div>
      </div>

      <fieldset class="field">
        <legend>{{ t('start.detail') }}</legend>
        <label v-for="d in details" :key="d" class="radio">
          <input v-model="choice.detail" type="radio" name="detail" :value="d">
          <span>{{ detailName(d) }} <span class="quiet">{{ translate(lang, `detail.${d}.hint`) }}</span></span>
        </label>
      </fieldset>
    </div>

    <p v-if="problem" id="start-problem" class="problem" role="alert">{{ problem }}</p>
    <button class="primary" type="submit" :disabled="submitting">
      {{ t(submitting ? 'start.submitting' : 'start.submit') }}
    </button>
  </form>
</template>
