<script setup>
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { errorText, t } from '../i18n.js'
import { obsidianLink } from '../lib/export.js'
import { exportNote, saveToObsidian, state } from '../state.js'
import AppIcon from './AppIcon.vue'

const props = defineProps({ noteId: { type: Number, required: true } })

const menu = ref(null)
const busy = ref('')
const problem = ref(null)
const savedPath = ref('')
const formats = computed(() => state.settings?.exports ?? [])

function close() {
  menu.value.open = false
}
const onPointerDown = (event) => {
  if (menu.value?.open && !menu.value.contains(event.target)) close()
}
onMounted(() => document.addEventListener('pointerdown', onPointerDown))
onUnmounted(() => document.removeEventListener('pointerdown', onPointerDown))

function onEscape() {
  close()
  menu.value.querySelector('summary').focus()
}

async function run(format) {
  onEscape()
  busy.value = format
  problem.value = null
  savedPath.value = ''
  try {
    if (format === 'obsidian') {
      savedPath.value = (await saveToObsidian(props.noteId)).path
    } else {
      const { blob, name } = await exportNote(props.noteId, format)
      const link = document.createElement('a')
      link.href = URL.createObjectURL(blob)
      link.download = name
      link.click()
      setTimeout(() => URL.revokeObjectURL(link.href), 60_000)
    }
  } catch (error) {
    problem.value = error
  } finally {
    busy.value = ''
  }
}
</script>

<template>
  <details v-if="formats.length" ref="menu" class="menu" @keydown.esc="onEscape">
    <summary class="button"><AppIcon name="download" /> {{ t('export.menu') }}</summary>
    <ul>
      <li v-for="format in formats" :key="format">
        <button class="plain" type="button" :disabled="busy !== ''" @click="run(format)">{{ t(`export.${format}`) }}</button>
      </li>
    </ul>
  </details>
  <span role="status">
    <template v-if="busy">{{ t('export.busy') }}</template>
    <template v-else-if="savedPath">{{ t('export.saved') }} <a :href="obsidianLink(savedPath)">{{ t('export.open') }}</a></template>
    <span v-else-if="problem" class="problem">{{ problem.code === 'internal' ? t('export.failed') : errorText(problem) }}</span>
  </span>
</template>
