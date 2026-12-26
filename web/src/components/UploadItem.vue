<script setup>
import { computed } from 'vue'
import { lang, t } from '../i18n.js'
import { fileSize } from '../lib/format.js'
import { cancelUpload } from '../state.js'

const props = defineProps({ upload: { type: Object, required: true } })
const sent = computed(() => props.upload.loaded >= props.upload.total)
</script>

<template>
  <li class="job">
    <p class="name">{{ upload.name }}</p>
    <p class="state">
      <mark>{{ t(sent ? 'upload.checking' : 'upload.sending') }}</mark>
      <span v-if="!sent" class="quiet">
        {{ t('upload.amount', { loaded: fileSize(upload.loaded, lang), total: fileSize(upload.total, lang) }) }}
      </span>
    </p>
    <progress v-if="!sent" :value="upload.loaded" :max="upload.total" :aria-label="t('upload.progress')"></progress>
    <div class="actions">
      <button type="button" @click="cancelUpload">{{ t('jobs.cancel') }}</button>
    </div>
  </li>
</template>
