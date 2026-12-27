<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { lang, t } from '../i18n.js'
import { remember, resumeAt, SPEEDS, validSpeed } from '../lib/playback.js'
import { load, save } from '../lib/prefs.js'
import SegmentedControl from './SegmentedControl.vue'

const props = defineProps({
  noteId: { type: Number, required: true },
  src: { type: String, required: true },
})

const SAVE_EVERY_MS = 3000

const audio = ref(null)
const speed = ref(String(validSpeed(load('speed'))))
const speeds = computed(() => SPEEDS.map((value) => ({
  value: String(value), label: `${value.toLocaleString(lang.value)}x`,
})))
let lastSave = 0

function applySpeed() {
  // The browser goes back to the default speed when it loads another file.
  audio.value.defaultPlaybackRate = Number(speed.value)
  audio.value.playbackRate = Number(speed.value)
}
watch(speed, () => {
  save('speed', Number(speed.value))
  applySpeed()
})

function resume() {
  audio.value.currentTime = resumeAt(load('positions'), props.noteId, audio.value.duration)
}

// The browser can still send an event after the player is gone.
function savePosition() {
  if (!audio.value) return
  const { readyState, currentTime, duration } = audio.value
  if (!readyState) return // nothing is loaded, so the time says nothing
  lastSave = Date.now()
  save('positions', remember(load('positions'), props.noteId, currentTime, duration))
}
function onTime() {
  if (audio.value && !audio.value.paused && Date.now() - lastSave > SAVE_EVERY_MS) savePosition()
}
// Closing the page does not always pause the audio first.
const onHide = () => {
  if (!audio.value.paused) savePosition()
}

onMounted(() => {
  applySpeed()
  window.addEventListener('pagehide', onHide)
})
onBeforeUnmount(() => {
  onHide()
  window.removeEventListener('pagehide', onHide)
})
</script>

<template>
  <div class="player">
    <audio
      ref="audio" controls preload="metadata" :src="src"
      @loadedmetadata="resume" @timeupdate="onTime" @pause="savePosition" @seeked="savePosition"
    ></audio>
    <SegmentedControl v-model="speed" :label="t('listen.speed')" :options="speeds" />
  </div>
</template>
