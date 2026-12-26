<script setup>
import { ref } from 'vue'
import { clock } from '../lib/format.js'
import AppIcon from './AppIcon.vue'

defineProps({ note: { type: Object, required: true } })
const missing = ref(false)
</script>

<template>
  <span class="cover">
    <AppIcon :name="note.source === 'file' ? 'file' : 'video'" />
    <img
      v-if="note.source === 'youtube' && !missing"
      :src="`/api/videos/${note.video_id}/thumbnail`" alt="" loading="lazy" width="320" height="180"
      @error="missing = true"
    >
    <span v-if="note.duration" class="length">{{ clock(note.duration) }}</span>
  </span>
</template>
