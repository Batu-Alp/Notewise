<script setup>
import { computed, watchEffect } from 'vue'
import { t } from '../i18n.js'
import { noteHash } from '../lib/route.js'
import { dismissFinished, state } from '../state.js'
import AppIcon from './AppIcon.vue'

const props = defineProps({ openNote: { type: Number, default: null } })

// The home page shows what went wrong in full.
const notices = computed(() => state.finished.filter((job) => job.status === 'done' || props.openNote !== null).map((job) => ({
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
  <p v-for="notice in notices" :key="notice.id" class="notice" :class="{ good: notice.noteId !== null }">
    <span class="text">{{ notice.text }}</span>
    <a class="button" :href="notice.noteId === null ? '#/' : noteHash(notice.noteId)">
      {{ t(notice.noteId === null ? 'finished.look' : 'finished.read') }}
    </a>
    <button class="icon" type="button" :aria-label="t('app.close')" @click="dismissFinished(notice.id)">
      <AppIcon name="close" />
    </button>
  </p>
</template>
