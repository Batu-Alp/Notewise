<script setup>
import { computed } from 'vue'
import { lang, t } from '../i18n.js'
import { fileSize } from '../lib/format.js'
import { cancelUpload } from '../state.js'

const props = defineProps({ upload: { type: Object, required: true } })
const sent = computed(() => props.upload.loaded >= props.upload.total)
</script>

<template>
  <li class="card job">
    <div class="job-head">
      <p class="name">{{ upload.name }}</p>
      <button type="button" @click="cancelUpload">{{ t('work.cancel') }}</button>
    </div>
    <progress :value="sent ? undefined : upload.loaded" :max="upload.total" :aria-label="t('work.progress')"></progress>
    <p class="quiet">
      {{ t(sent ? 'upload.checking' : 'upload.sending') }}
      <template v-if="!sent">({{ t('upload.amount', { loaded: fileSize(upload.loaded, lang), total: fileSize(upload.total, lang) }) }})</template>
    </p>
  </li>
</template>
