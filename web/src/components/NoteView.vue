<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import { detailName, errorText, lang, t } from '../i18n.js'
import { clock, languageName } from '../lib/format.js'
import { renderNote } from '../lib/markdown.js'
import { load, save } from '../lib/prefs.js'
import { setTried } from '../lib/tried.js'
import { getNote, state } from '../state.js'
import AppIcon from './AppIcon.vue'
import ExportMenu from './ExportMenu.vue'
import ListenPanel from './ListenPanel.vue'
import NoteDetails from './NoteDetails.vue'
import NoteOutline from './NoteOutline.vue'

const props = defineProps({
  id: { type: Number, required: true },
  section: { type: String, default: '' },
})
defineEmits(['delete'])

const note = ref(null)
const problem = ref(null)
const copyResult = ref('')
// The saved ticks are read once per note. After that the checkboxes keep them.
const rendered = computed(() => renderNote(note.value.markdown, load('tried')?.[note.value.id]))
const facts = computed(() => [
  note.value.channel || t('notes.localFile'),
  note.value.duration && clock(note.value.duration),
  languageName(note.value.language, lang.value),
  detailName(note.value.detail),
].filter(Boolean).join(' · '))

async function loadNote() {
  const id = props.id
  note.value = null
  problem.value = null
  copyResult.value = ''
  try {
    const answer = await getNote(id)
    if (id !== props.id) return // another note was opened meanwhile
    note.value = answer
    document.title = `${answer.title || t('notes.untitled')} – Notewise`
    await nextTick()
    if (props.section) showSection(props.section)
  } catch (error) {
    if (id === props.id) problem.value = error
  }
}

function showSection(section) {
  const heading = document.getElementById(section)
  heading?.scrollIntoView()
  heading?.focus({ preventScroll: true })
}

function tick({ target }) {
  const thing = rendered.value.things[target.dataset.thing]
  save('tried', setTried(load('tried'), note.value.id, thing, target.checked))
}

// Word and mail programs take the formatted text, editors the Markdown.
async function copy() {
  try {
    await navigator.clipboard.write([new ClipboardItem({
      'text/html': new Blob([rendered.value.full], { type: 'text/html' }),
      'text/plain': new Blob([note.value.markdown], { type: 'text/plain' }),
    })])
    copyResult.value = 'note.copied'
  } catch {
    copyResult.value = 'note.copyFailed'
  }
}

watch(() => props.id, loadNote, { immediate: true })
watch(() => props.section, (section) => {
  if (!note.value) return
  if (section) showSection(section)
  else window.scrollTo(0, 0)
})
watch(() => state.connectionError, (error) => {
  if (!error && problem.value) loadNote()
})
</script>

<template>
  <div class="note">
    <a class="back" href="#/"><AppIcon name="back" /> {{ t('note.back') }}</a>
    <template v-if="note">
      <header class="note-head">
        <h1 :lang="note.language">{{ note.title || t('notes.untitled') }}</h1>
        <p class="quiet">{{ facts }}</p>
        <div class="tools">
          <a v-if="note.url.startsWith('https://')" class="button" :href="note.url" target="_blank" rel="noopener noreferrer">
            <AppIcon name="external" /> {{ t('note.watch') }}
          </a>
          <button type="button" @click="copy"><AppIcon name="copy" /> {{ t('note.copy') }}</button>
          <ExportMenu :key="note.id" :note-id="note.id" />
          <button type="button" @click="$emit('delete', note)"><AppIcon name="trash" /> {{ t('note.delete') }}</button>
          <span role="status">{{ copyResult && t(copyResult) }}</span>
        </div>
      </header>
      <div class="columns">
        <div>
          <details v-if="rendered.outline.length" class="outline-top card">
            <summary>{{ t('note.outline') }}</summary>
            <NoteOutline :note-id="note.id" :outline="rendered.outline" @open="showSection" />
          </details>
          <ListenPanel :key="note.id" :note="note" />
          <div class="card paper">
            <p v-if="note.source === 'youtube'" class="quiet times-hint">{{ t('note.timesHint') }}</p>
            <!-- The only v-html in the app: renderNote escapes HTML in the note. -->
            <article class="prose" :lang="note.language" @change="tick" v-html="rendered.html"></article>
          </div>
          <NoteDetails :note="note" />
        </div>
        <aside v-if="rendered.outline.length" class="outline-side">
          <h2>{{ t('note.outline') }}</h2>
          <NoteOutline :note-id="note.id" :outline="rendered.outline" @open="showSection" />
        </aside>
      </div>
    </template>
    <div v-else-if="problem" role="alert">
      <p>{{ problem.code === 'not_found' ? t('note.missing') : errorText(problem) }}</p>
      <button v-if="problem.code !== 'not_found'" type="button" @click="loadNote">{{ t('app.retry') }}</button>
    </div>
    <p v-else class="quiet">{{ t('notes.loading') }}</p>
  </div>
</template>
