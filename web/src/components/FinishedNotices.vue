<script setup>
import { computed, watchEffect } from 'vue'
import { t } from '../i18n.js'
import { noteHash } from '../lib/route.js'
import { dismissFinished, state } from '../state.js'
import IconClose from './IconClose.vue'

const props = defineProps({ openNote: { type: Number, default: null } })

const notices = computed(() => state.finished.map((job) => ({
  id: job.id,
  noteId: job.note_id,
  text: t(job.status === 'done' ? 'finished.done' : 'finished.failed', { title: job.title || job.input }),
})))

// The offer has served its purpose once the note is open.
watchEffect(() => {
  const job = state.finished.find((j) => j.note_id !== null && j.note_id === props.openNote)
  if (job) dismissFinished(job.id)
})
</script>

<template>
  <p v-for="notice in notices" :key="notice.id" class="notice finished">
    <span class="text">{{ notice.text }}</span>
    <a :href="notice.noteId === null ? '#/' : noteHash(notice.noteId)">
      {{ t(notice.noteId === null ? 'jobs.title' : 'jobs.open') }}
    </a>
    <button class="icon" type="button" :aria-label="t('app.close')" @click="dismissFinished(notice.id)">
      <IconClose />
    </button>
  </p>
</template>
