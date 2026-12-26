<script setup>
import { computed } from 'vue'
import { lang, t } from '../i18n.js'
import { percent } from '../lib/format.js'
import { state } from '../state.js'
import AppIcon from './AppIcon.vue'

defineProps({ reading: { type: Boolean, required: true } })
defineEmits(['settings'])

const running = computed(() => state.jobs?.find((j) => j.status === 'running'))
</script>

<template>
  <header class="bar">
    <a class="wordmark" href="#/"><span>Note</span>wise</a>
    <!-- The home page shows this in full. -->
    <a v-if="reading && running" class="working" href="#/">
      {{ t('app.preparing') }}{{ running.percent === null ? '…' : ` ${percent(running.percent, lang)}` }}
    </a>
    <span class="push"></span>
    <a v-if="reading" class="button new" href="#/">{{ t('app.new') }}</a>
    <button class="plain" type="button" aria-haspopup="dialog" @click="$emit('settings')">
      <AppIcon name="settings" /> {{ t('app.settings') }}
    </button>
  </header>
</template>
