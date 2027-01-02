<script setup>
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { detailName, errorText, lang, t } from '../i18n.js'
import { filterNotes, highlight } from '../lib/filter.js'
import { languageName } from '../lib/format.js'
import { noteHash } from '../lib/route.js'
import { hasActiveJob, loadRest, pinNote, searchNotes, state } from '../state.js'
import AppIcon from './AppIcon.vue'
import NoteCover from './NoteCover.vue'

const SEARCH_FROM = 2
const SEARCH_DELAY_MS = 200

defineEmits(['delete'])

const query = ref('')
const matches = ref(null) // Map from note ID to excerpt, null until the server has answered
const searchError = ref(null)
const pinError = ref(null)
let timer
let latest = 0

// Titles are found at once. The server also searches the text of the notes.
const shown = computed(() => {
  const notes = state.notes ?? []
  const titles = filterNotes(notes, query.value)
  return matches.value ? notes.filter((note) => matches.value.has(note.id) || titles.includes(note)) : titles
})

async function search() {
  const current = ++latest
  let found = null
  let failed = null
  try {
    found = new Map((await searchNotes(query.value.trim())).map(({ id, excerpt }) => [id, excerpt]))
  } catch (error) {
    failed = error
  }
  if (current !== latest) return // the query has changed
  matches.value = found
  searchError.value = failed
}
watch([query, () => state.notes], () => {
  clearTimeout(timer)
  latest++
  matches.value = null
  searchError.value = null
  if (query.value.trim()) timer = setTimeout(search, SEARCH_DELAY_MS)
})
onBeforeUnmount(() => {
  clearTimeout(timer)
  latest++
})

async function togglePin(note, button) {
  pinError.value = null
  try {
    await pinNote(note.id, !note.pinned)
  } catch (error) {
    pinError.value = error
  }
  await nextTick()
  button.focus({ preventScroll: true }) // a card that moves loses the focus
}

const date = computed(() => new Intl.DateTimeFormat(lang.value, { day: 'numeric', month: 'long' }))
</script>

<template>
  <section v-if="state.notes?.length" class="library" aria-labelledby="notes-title">
    <div class="library-head">
      <h2 id="notes-title">{{ t('notes.title') }}</h2>
      <div v-if="state.notes.length >= SEARCH_FROM || query" class="search">
        <AppIcon name="search" />
        <label class="visually-hidden" for="filter">{{ t('notes.filter') }}</label>
        <input id="filter" v-model="query" type="search" maxlength="200" :placeholder="t('notes.filterPlaceholder')" @keydown.esc="query = ''">
      </div>
    </div>
    <p v-if="searchError" role="alert">{{ errorText(searchError) }}</p>
    <p v-else-if="!shown.length" role="status">{{ matches ? t('notes.noMatch', { query }) : t('notes.searching') }}</p>
    <p v-if="pinError" role="alert">{{ errorText(pinError) }}</p>
    <ul class="grid">
      <li v-for="note in shown" :key="note.id" class="note-card">
        <a :href="noteHash(note.id)">
          <NoteCover :note="note" />
          <span class="title">{{ note.title || t('notes.untitled') }}</span>
        </a>
        <p v-if="matches?.get(note.id)" class="excerpt">
          <template v-for="(part, i) in highlight(matches.get(note.id), query)" :key="i"><mark v-if="part.hit">{{ part.text }}</mark><template v-else>{{ part.text }}</template></template>
        </p>
        <p class="quiet">{{ note.channel || t('notes.localFile') }}</p>
        <p class="quiet">{{ date.format(new Date(note.created_at)) }} · {{ languageName(note.language, lang) }} · {{ detailName(note.detail) }}</p>
        <button
          class="icon pin" type="button" :aria-pressed="note.pinned"
          :aria-label="t('notes.pin', { title: note.title })" :title="t(note.pinned ? 'note.unpin' : 'note.pin')"
          @click="togglePin(note, $event.currentTarget)"
        ><AppIcon name="pin" /></button>
        <button
          class="icon" type="button"
          :aria-label="t('notes.delete', { title: note.title })" :title="t('note.delete')"
          @click="$emit('delete', note)"
        ><AppIcon name="trash" /></button>
      </li>
    </ul>
  </section>

  <section v-else-if="state.notes && !hasActiveJob" class="library" aria-labelledby="intro-title">
    <h2 id="intro-title">{{ t('intro.title') }}</h2>
    <ol class="how">
      <li v-for="(step, i) in ['one', 'two', 'three']" :key="step">
        <span class="dot">{{ i + 1 }}</span>
        <div>
          <h3>{{ t(`intro.${step}`) }}</h3>
          <p class="quiet">{{ t(`intro.${step}Text`) }}</p>
        </div>
      </li>
    </ol>
  </section>

  <section v-else-if="!state.notes" class="library">
    <template v-if="state.notesError">
      <p>{{ errorText(state.notesError) }}</p>
      <button type="button" @click="loadRest">{{ t('app.retry') }}</button>
    </template>
    <p v-else class="quiet">{{ t('notes.loading') }}</p>
  </section>
</template>
