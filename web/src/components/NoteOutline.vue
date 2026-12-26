<script setup>
import { t } from '../i18n.js'
import { noteHash } from '../lib/route.js'

defineProps({
  noteId: { type: Number, required: true },
  outline: { type: Array, required: true },
})
defineEmits(['open'])
</script>

<template>
  <nav class="outline" :aria-label="t('note.outline')">
    <ol>
      <li v-for="item in outline" :key="item.id" :class="`level-${item.level}`">
        <!-- The click also works when the hash already names this section. -->
        <a :href="noteHash(noteId, item.id)" @click="$emit('open', item.id)">
          <span class="at">{{ item.time }}</span>
          <span>{{ item.title }}</span>
        </a>
      </li>
    </ol>
  </nav>
</template>
