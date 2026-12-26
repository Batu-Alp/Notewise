<script setup>
import { computed } from 'vue'
import { lang, setLang, t } from '../i18n.js'
import { percent, usd } from '../lib/format.js'
import { stateKey } from '../lib/jobs.js'
import { messages } from '../messages.js'
import { state } from '../state.js'

const running = computed(() => state.jobs?.find((j) => j.status === 'running'))
const progress = computed(() => {
  const stage = t(stateKey(running.value))
  return running.value.percent === null ? stage : `${stage} ${percent(running.value.percent, lang.value)}`
})
const limit = computed(() => state.usage?.limit_usd ?? 0)
const share = computed(() => Math.min(1, state.usage.cost_usd / limit.value))
const spending = computed(() => {
  const cost = usd(state.usage.cost_usd, lang.value)
  return limit.value
    ? t('usage.ofLimit', { cost, limit: usd(limit.value, lang.value) })
    : t('usage.month', { cost })
})
</script>

<template>
  <header class="bar">
    <a class="wordmark" href="#/">Notewise</a>
    <a class="new" href="#/">{{ t('app.new') }}</a>
    <a v-if="state.upload" class="running" href="#/">
      <mark>{{ t('upload.sending') }} {{ percent((100 * state.upload.loaded) / (state.upload.total || 1), lang) }}</mark>
    </a>
    <a v-if="running" class="running" href="#/">
      <mark>{{ progress }}</mark>
    </a>
    <div v-if="state.usage" class="usage">
      <span>{{ spending }}</span>
      <strong v-if="limit && share === 1">{{ t('usage.full') }}</strong>
      <span v-if="limit" class="track" aria-hidden="true"><span :style="{ width: `${share * 100}%` }"></span></span>
    </div>
    <div class="languages" role="group" :aria-label="t('app.language')">
      <button
        v-for="code in Object.keys(messages)"
        :key="code"
        type="button"
        :lang="code"
        :aria-pressed="lang === code"
        :aria-label="code === 'tr' ? 'Türkçe' : 'English'"
        @click="setLang(code)"
      >{{ code.toUpperCase() }}</button>
    </div>
  </header>
</template>
