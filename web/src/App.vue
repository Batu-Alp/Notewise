<script setup>
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import AppHeader from './components/AppHeader.vue'
import DeleteDialog from './components/DeleteDialog.vue'
import FinishedNotices from './components/FinishedNotices.vue'
import JobList from './components/JobList.vue'
import NoteList from './components/NoteList.vue'
import NoteView from './components/NoteView.vue'
import StartForm from './components/StartForm.vue'
import { errorText, t } from './i18n.js'
import { hasFiles } from './lib/drop.js'
import { stateKey } from './lib/jobs.js'
import { parseHash } from './lib/route.js'
import { state } from './state.js'

const route = ref(parseHash(location.hash))
const onHashChange = () => {
  route.value = parseHash(location.hash)
}

const main = ref(null)
const noteToDelete = ref(null)

async function onDeleted(id) {
  if (route.value.noteId === id) location.hash = '#/'
  // The button that opened the dialog is gone with its note. Until the dialog
  // has closed, the page behind it cannot take the focus.
  await nextTick()
  main.value.focus({ preventScroll: true })
}

// A file dropped beside the form would otherwise replace the page.
const ignoreDrop = (event) => {
  if (hasFiles(event)) event.preventDefault()
}

onMounted(() => {
  window.addEventListener('hashchange', onHashChange)
  window.addEventListener('dragover', ignoreDrop)
  window.addEventListener('drop', ignoreDrop)
})
onUnmounted(() => {
  window.removeEventListener('hashchange', onHashChange)
  window.removeEventListener('dragover', ignoreDrop)
  window.removeEventListener('drop', ignoreDrop)
})

watch(() => route.value.noteId, (id) => {
  if (id === null) document.title = 'Notewise'
  window.scrollTo(0, 0)
  main.value?.focus({ preventScroll: true })
})

// Read out when the stage changes, not for every percent or second.
const announcement = computed(() => {
  const job = state.jobs?.find((j) => j.status === 'running')
  return job ? `${job.title || job.input}: ${t(stateKey(job))}` : ''
})
</script>

<template>
  <button class="skip" type="button" @click="main.focus()">{{ t('app.skip') }}</button>
  <AppHeader />
  <p class="visually-hidden" aria-live="polite">{{ announcement }}</p>

  <div class="layout" :class="{ reading: route.noteId !== null }">
    <main ref="main" tabindex="-1">
      <div role="status">
        <p v-if="state.connectionError" class="notice">
          <template v-if="state.connectionError.code === 'offline'">
            <strong>{{ t('offline.title') }}</strong> {{ t('offline.text') }}
          </template>
          <template v-else>{{ errorText(state.connectionError) }}</template>
        </p>
        <!-- The form shows this error itself, but it is hidden behind a note. -->
        <p v-if="state.uploadError && route.noteId !== null" class="notice">
          {{ errorText(state.uploadError) }} <a href="#/">{{ t('app.new') }}</a>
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
      <div v-show="route.noteId === null" class="home">
        <StartForm />
        <JobList />
      </div>
    </main>
    <NoteList :open-note="route.noteId" @delete="noteToDelete = $event" />
  </div>

  <DeleteDialog :note="noteToDelete" @close="noteToDelete = null" @deleted="onDeleted" />
</template>
