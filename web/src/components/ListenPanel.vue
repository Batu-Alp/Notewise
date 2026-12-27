<script setup>
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { errorText, t } from '../i18n.js'
import { createPoller } from '../lib/polling.js'
import { problemKey } from '../lib/problems.js'
import { cancelListening, getListening, loadUsage, startListening } from '../state.js'
import AppIcon from './AppIcon.vue'
import AudioPlayer from './AudioPlayer.vue'

const props = defineProps({ note: { type: Object, required: true } })

const spoken = ref(null) // null until loaded
const problem = ref(null) // why the last request failed
const busy = ref(false)
let gone = false

const working = computed(() => ['queued', 'writing', 'speaking'].includes(spoken.value?.status))
const paragraphs = computed(() => spoken.value.script.split(/\n+/))

const poller = createPoller({
  poll: () => update(getListening),
  state: () => ({ visible: !gone && !document.hidden, offline: problem.value?.code === 'offline', active: working.value }),
})

async function update(request) {
  const wasWorking = working.value
  try {
    spoken.value = await request(props.note.id)
    problem.value = null
  } catch (error) {
    problem.value = error
  }
  if (wasWorking && !working.value) loadUsage()
}

async function change(request) {
  busy.value = true
  await update(request)
  busy.value = false
  if (!problem.value) poller.now()
}

const onVisible = () => {
  if (!document.hidden) poller.now()
}
onMounted(() => {
  poller.now()
  document.addEventListener('visibilitychange', onVisible)
})
onUnmounted(() => {
  gone = true
  document.removeEventListener('visibilitychange', onVisible)
})
</script>

<template>
  <section v-if="spoken" class="card listen" :aria-label="t('listen.title')">
    <div class="listen-head">
      <div>
        <h2><AppIcon name="sound" /> {{ t('listen.title') }}</h2>
        <p class="quiet" role="status">
          <template v-if="working">{{ t(`listen.${spoken.status}`) }}</template>
          <template v-else-if="spoken.status === 'none'">{{ t(spoken.script ? 'listen.textOnly' : 'listen.intro') }}</template>
          <template v-else-if="spoken.status === 'done' && !spoken.audio_url">{{ t('listen.noVoice') }}</template>
        </p>
      </div>
      <button v-if="working" type="button" :disabled="busy" @click="change(cancelListening)">{{ t('work.cancel') }}</button>
      <button v-else-if="spoken.status === 'none'" type="button" :disabled="busy" @click="change(startListening)">{{ t('listen.start') }}</button>
      <a v-else-if="spoken.audio_url" class="button" :href="spoken.audio_url" :download="`${note.title || t('notes.untitled')}.mp3`">
        <AppIcon name="download" /> {{ t('listen.download') }}
      </a>
    </div>
    <progress v-if="working" :aria-label="t('work.progress')"></progress>
    <div v-if="spoken.status === 'failed'" role="alert">
      <p class="problem">{{ t(problemKey(spoken)) }}</p>
      <button type="button" :disabled="busy" @click="change(startListening)">{{ t('app.retry') }}</button>
      <details><summary>{{ t('problem.technical') }}</summary><code lang="en">{{ spoken.error }}</code></details>
    </div>
    <p v-if="problem" class="problem" role="alert">{{ errorText(problem) }}</p>
    <AudioPlayer v-if="spoken.audio_url" :note-id="note.id" :src="spoken.audio_url" />
    <details v-if="spoken.script">
      <summary>{{ t('listen.read') }}</summary>
      <div class="script" :lang="note.language">
        <p v-for="(paragraph, i) in paragraphs" :key="i">{{ paragraph }}</p>
      </div>
      <p v-if="spoken.audio_url && !working" class="quiet again">
        {{ t('listen.againHint') }}
        <button class="plain" type="button" :disabled="busy" @click="change(startListening)">{{ t('listen.again') }}</button>
      </p>
    </details>
  </section>
</template>
