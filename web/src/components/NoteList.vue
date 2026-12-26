<script setup>
import { computed, ref } from 'vue'
import { errorText, lang, t } from '../i18n.js'
import { filterNotes } from '../lib/filter.js'
import { clock } from '../lib/format.js'
import { noteHash } from '../lib/route.js'
import { loadRest, state } from '../state.js'
import IconClose from './IconClose.vue'

defineProps({ openNote: { type: Number, default: null } })
defineEmits(['delete'])

const query = ref('')
const shown = computed(() => filterNotes(state.notes ?? [], query.value))
const date = computed(() => new Intl.DateTimeFormat(lang.value, { day: 'numeric', month: 'short', year: 'numeric' }))
</script>

<template>
  <nav class="library" aria-labelledby="notes-title">
    <div class="shelf">
      <h2 id="notes-title">{{ t('notes.title') }}</h2>
      <template v-if="state.notes?.length">
        <label class="visually-hidden" for="filter">{{ t('notes.filter') }}</label>
        <input id="filter" v-model="query" type="search" :placeholder="t('notes.filterPlaceholder')" @keydown.esc="query = ''">
        <p v-if="!shown.length" class="quiet">{{ t('notes.noMatch', { query }) }}</p>
        <ul>
          <li v-for="note in shown" :key="note.id" :class="{ open: note.id === openNote }">
            <a :href="noteHash(note.id)" :aria-current="note.id === openNote ? 'page' : undefined">
              <span class="title">{{ note.title || t('notes.untitled') }}</span>
              <span class="quiet">
                <span v-if="note.duration" class="length">{{ clock(note.duration) }}</span>
                <span>{{ note.channel || t('notes.localFile') }}</span>
                <span>{{ note.language.toUpperCase() }}</span>
                <span>{{ date.format(new Date(note.created_at)) }}</span>
              </span>
            </a>
            <button
              class="icon" type="button"
              :aria-label="t('notes.delete', { title: note.title })"
              :title="t('note.delete')"
              @click="$emit('delete', note)"
            ><IconClose /></button>
          </li>
        </ul>
      </template>
      <p v-else-if="state.notes" class="quiet">{{ t('notes.empty') }}</p>
      <template v-else-if="state.notesError">
        <p class="quiet">{{ errorText(state.notesError) }}</p>
        <button type="button" @click="loadRest">{{ t('app.retry') }}</button>
      </template>
      <p v-else class="quiet">{{ t('notes.loading') }}</p>
    </div>
  </nav>
</template>
