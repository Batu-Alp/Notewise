<script setup>
import { computed } from 'vue'
import { lang, t } from '../i18n.js'
import { usd } from '../lib/format.js'

const props = defineProps({ note: { type: Object, required: true } })

const rows = computed(() => {
  const { note } = props
  const number = new Intl.NumberFormat(lang.value)
  const transcript = `transcript.${note.transcript}`
  return [
    ['note.transcript', note.transcript && (t(transcript) === transcript ? note.transcript : t(transcript))],
    // Notes from before the database have no model, and no usage either.
    ['note.model', note.model],
    ['note.tokens', note.model && t('note.tokenCounts', {
      input: number.format(note.input_tokens), output: number.format(note.output_tokens),
    })],
    ['note.cost', note.model && usd(note.cost_usd, lang.value, 4)],
    ['note.created', new Intl.DateTimeFormat(lang.value, { dateStyle: 'long', timeStyle: 'short' }).format(new Date(note.created_at))],
    ['note.path', note.path],
  ].filter(([, value]) => value)
})
</script>

<template>
  <details class="details">
    <summary>{{ t('note.details') }}</summary>
    <dl>
      <template v-for="[label, value] in rows" :key="label">
        <dt>{{ t(label) }}</dt>
        <dd>{{ value }}</dd>
      </template>
    </dl>
  </details>
</template>
