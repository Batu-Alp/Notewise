<script setup>
import { computed, ref } from 'vue'
import { detailName, errorText, lang, t } from '../i18n.js'
import { filterNotes } from '../lib/filter.js'
import { languageName } from '../lib/format.js'
import { noteHash } from '../lib/route.js'
import { hasActiveJob, loadRest, state } from '../state.js'
import AppIcon from './AppIcon.vue'
import NoteCover from './NoteCover.vue'

const SEARCH_FROM = 4 // fewer notes are seen at a glance

defineEmits(['delete'])

const query = ref('')
const shown = computed(() => filterNotes(state.notes ?? [], query.value))
const date = computed(() => new Intl.DateTimeFormat(lang.value, { day: 'numeric', month: 'long' }))
</script>

<template>
  <section v-if="state.notes?.length" class="library" aria-labelledby="notes-title">
    <div class="library-head">
      <h2 id="notes-title">{{ t('notes.title') }}</h2>
      <div v-if="state.notes.length >= SEARCH_FROM || query" class="search">
        <AppIcon name="search" />
        <label class="visually-hidden" for="filter">{{ t('notes.filter') }}</label>
        <input id="filter" v-model="query" type="search" :placeholder="t('notes.filterPlaceholder')" @keydown.esc="query = ''">
      </div>
    </div>
    <p v-if="!shown.length">{{ t('notes.noMatch', { query }) }}</p>
    <ul class="grid">
      <li v-for="note in shown" :key="note.id" class="note-card">
        <a :href="noteHash(note.id)">
          <NoteCover :note="note" />
          <span class="title">{{ note.title || t('notes.untitled') }}</span>
        </a>
        <p class="quiet">{{ note.channel || t('notes.localFile') }}</p>
        <p class="quiet">{{ date.format(new Date(note.created_at)) }} · {{ languageName(note.language, lang) }} · {{ detailName(note.detail) }}</p>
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
