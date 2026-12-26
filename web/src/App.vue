<script setup>
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import AppHeader from './components/AppHeader.vue'
import DeleteDialog from './components/DeleteDialog.vue'
import FinishedNotices from './components/FinishedNotices.vue'
import NoteGrid from './components/NoteGrid.vue'
import NoteView from './components/NoteView.vue'
import SettingsDialog from './components/SettingsDialog.vue'
import StartForm from './components/StartForm.vue'
import WorkList from './components/WorkList.vue'
import { errorText, t } from './i18n.js'
import { STEPS, stepOf } from './lib/jobs.js'
import { parseHash } from './lib/route.js'
import { state } from './state.js'

const route = ref(parseHash(location.hash))
const onHashChange = () => {
  route.value = parseHash(location.hash)
}

const main = ref(null)
const noteToDelete = ref(null)
const settings = ref(null)

async function onDeleted(id) {
  if (route.value.noteId === id) location.hash = '#/'
  // The button that opened the dialog is gone with its note. Until the dialog
  // has closed, the page behind it cannot take the focus.
  await nextTick()
  main.value.focus({ preventScroll: true })
}

onMounted(() => window.addEventListener('hashchange', onHashChange))
onUnmounted(() => window.removeEventListener('hashchange', onHashChange))

watch(() => route.value.noteId, (id) => {
  if (id === null) document.title = 'Notewise'
  window.scrollTo(0, 0)
  main.value?.focus({ preventScroll: true })
})

// Read out when the stage changes, not for every percent or second.
const announcement = computed(() => {
  const job = state.jobs?.find((j) => j.status === 'running')
  return job ? `${job.title || job.input}: ${t(`step.${STEPS[stepOf(job)]}`)}` : ''
})
</script>

<template>
  <button class="skip" type="button" @click="main.focus()">{{ t('app.skip') }}</button>
  <AppHeader :reading="route.noteId !== null" @settings="settings.open()" />
  <p class="visually-hidden" aria-live="polite">{{ announcement }}</p>

  <main ref="main" tabindex="-1">
    <div role="status">
      <p v-if="state.connectionError" class="notice warning">
        <span v-if="state.connectionError.code === 'offline'">
          <strong>{{ t('offline.title') }}</strong> {{ t('offline.text') }}
        </span>
        <span v-else>{{ errorText(state.connectionError) }}</span>
      </p>
      <!-- The form shows this error itself, but it is hidden behind a note. -->
      <p v-if="state.uploadError && route.noteId !== null" class="notice warning">
        <span class="text">{{ errorText(state.uploadError) }}</span> <a href="#/">{{ t('app.new') }}</a>
      </p>
      <FinishedNotices :open-note="route.noteId" />
    </div>

    <NoteView
      v-if="route.noteId !== null"
      :id="route.noteId"
      :section="route.section"
      @delete="noteToDelete = $event"
    />
    <!-- v-show keeps a chosen file while a note is read. -->
    <div v-show="route.noteId === null">
      <StartForm :active="route.noteId === null" />
      <WorkList />
      <NoteGrid @delete="noteToDelete = $event" />
    </div>
  </main>

  <SettingsDialog ref="settings" />
  <DeleteDialog :note="noteToDelete" @close="noteToDelete = null" @deleted="onDeleted" />
</template>
