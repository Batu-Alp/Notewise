<script setup>
import { onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { errorText, lang, t } from '../i18n.js'
import { hasFiles } from '../lib/drop.js'
import { fileSize } from '../lib/format.js'
import { defaults } from '../settings.js'
import { createFileJob, createJob, state } from '../state.js'
import AppIcon from './AppIcon.vue'
import NoteOptions from './NoteOptions.vue'

const props = defineProps({ active: { type: Boolean, required: true } })

const url = ref('')
const file = ref(null)
const options = reactive({ ...defaults })
const submitting = ref(false)
const problem = ref('')
const dragging = ref(false)
const fileInput = ref(null)

watch(defaults, (value) => Object.assign(options, value))

function takeFile(files) {
  if (!files?.length) return
  file.value = files[0]
  problem.value = ''
}

function onPick(event) {
  takeFile(event.target.files)
  event.target.value = '' // so that the same file can be chosen again
}

// A file can be dropped anywhere on the page. Without preventDefault the
// browser would leave Notewise and open it.
function onDragOver(event) {
  if (!hasFiles(event)) return
  event.preventDefault()
  dragging.value = props.active
}

function onDrop(event) {
  if (!hasFiles(event)) return
  event.preventDefault()
  dragging.value = false
  if (props.active) takeFile(event.dataTransfer.files)
}

function onDragLeave(event) {
  if (event.relatedTarget === null) dragging.value = false // left the window
}

const listeners = { dragover: onDragOver, drop: onDrop, dragleave: onDragLeave }
onMounted(() => {
  for (const [name, listener] of Object.entries(listeners)) window.addEventListener(name, listener)
})
onUnmounted(() => {
  for (const [name, listener] of Object.entries(listeners)) window.removeEventListener(name, listener)
})

async function submit() {
  problem.value = ''
  if (!file.value && !url.value.trim()) problem.value = t('start.empty')
  else if (file.value && state.upload) problem.value = t('start.uploadBusy')
  if (problem.value) return
  if (file.value) return submitFile()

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

// The upload is shown below, so the form is free for the next video.
async function submitFile() {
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
  <section class="start" aria-labelledby="start-title">
    <h1 id="start-title">{{ t('start.title') }}</h1>
    <p class="intro">{{ t('start.intro') }}</p>

    <div v-if="state.settings && !state.settings.ready" class="notice warning">
      <div>
        <strong>{{ t('start.notReady') }}</strong>
        <p>{{ t('start.notReadyHint') }}</p>
        <details>
          <summary>{{ t('problem.technical') }}</summary>
          <code lang="en">{{ state.settings.problem }}</code>
        </details>
      </div>
    </div>

    <form class="card" novalidate @submit.prevent="submit">
      <div class="source">
        <div v-if="file" class="chosen">
          <AppIcon name="file" />
          <span class="name">{{ file.name }}</span>
          <span class="quiet">{{ fileSize(file.size, lang) }}</span>
          <button class="plain" type="button" @click="file = null">{{ t('start.removeFile') }}</button>
        </div>
        <template v-else>
          <label class="visually-hidden" for="url">{{ t('start.link') }}</label>
          <input
            id="url"
            v-model="url"
            type="url"
            autocomplete="off"
            spellcheck="false"
            :placeholder="t('start.linkPlaceholder')"
            :aria-invalid="problem !== ''"
            :aria-describedby="problem ? 'start-problem' : undefined"
          >
        </template>
        <button class="primary" type="submit" :disabled="submitting || state.settings?.ready === false">
          {{ t(submitting ? 'start.submitting' : 'start.submit') }}
        </button>
      </div>
      <p v-if="problem" id="start-problem" class="problem" role="alert">{{ problem }}</p>
      <p v-if="!file" class="alternative">
        <button class="plain" type="button" @click="fileInput.click()">
          <AppIcon name="video" /> {{ t('start.chooseFile') }}
        </button>
        <span class="quiet">{{ t('start.orDrop') }}</span>
      </p>
      <input ref="fileInput" type="file" accept="video/*,audio/*,.mkv" hidden @change="onPick">
      <NoteOptions :model-value="options" />
    </form>

    <div v-if="dragging" class="drop-target">{{ t('start.dropNow') }}</div>
  </section>
</template>
