<script setup>
import { computed } from 'vue'
import { detailName, lang, t } from '../i18n.js'
import { clock, languageName, usd } from '../lib/format.js'

const props = defineProps({ note: { type: Object, required: true } })

const rows = computed(() => {
  const { note } = props
  const number = new Intl.NumberFormat(lang.value)
  const transcript = `transcript.${note.transcript}`
  return [
    ['note.channel', note.channel],
    ['note.duration', note.duration ? clock(note.duration) : ''],
    ['start.language', languageName(note.language, lang.value)],
    ['start.detail', detailName(note.detail)],
    ['note.transcript', note.transcript && (t(transcript) === transcript ? note.transcript : t(transcript))],
    ['note.model', note.model || t('note.unknown')],
    // Notes from before the database have no model, and no usage either.
    ['note.tokens', note.model && t('note.tokenCounts', {
      input: number.format(note.input_tokens), output: number.format(note.output_tokens),
    })],
    ['note.cost', note.model && usd(note.cost_usd, lang.value, 4)],
    ['note.created', new Intl.DateTimeFormat(lang.value, { dateStyle: 'long', timeStyle: 'short' }).format(new Date(note.created_at))],
  ].filter(([, value]) => value)
})
</script>

<template>
  <details class="details">
    <summary>{{ t('note.details') }}</summary>
    <dl>
      <template v-if="note.url.startsWith('https://')">
        <dt>{{ t('note.video') }}</dt>
        <dd><a :href="note.url" target="_blank" rel="noopener noreferrer">{{ note.url }}</a></dd>
      </template>
      <template v-for="[label, value] in rows" :key="label">
        <dt>{{ t(label) }}</dt>
        <dd>{{ value }}</dd>
      </template>
      <dt>{{ t('note.path') }}</dt>
      <dd><code>{{ note.path }}</code></dd>
    </dl>
  </details>
</template>
