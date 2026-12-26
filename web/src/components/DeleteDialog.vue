<script setup>
import { ref, watch } from 'vue'
import { errorText, t } from '../i18n.js'
import { deleteNote } from '../state.js'

const props = defineProps({ note: { type: Object, default: null } })
const emit = defineEmits(['close', 'deleted'])

const dialog = ref(null)
const busy = ref(false)
const problem = ref('')

watch(() => props.note, (note) => {
  problem.value = ''
  if (note) dialog.value.showModal()
  else dialog.value.close()
}, { flush: 'post' })

async function confirm() {
  const { id } = props.note
  busy.value = true
  try {
    await deleteNote(id)
    emit('close')
    emit('deleted', id)
  } catch (error) {
    problem.value = errorText(error)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <dialog ref="dialog" aria-labelledby="delete-title" @close="$emit('close')">
    <template v-if="note">
      <h2 id="delete-title">{{ t('delete.title') }}</h2>
      <p>{{ t('delete.text', { title: note.title || t('notes.untitled') }) }}</p>
      <p><code>{{ note.path }}</code></p>
      <p v-if="problem" class="problem" role="alert">{{ problem }}</p>
      <div class="actions">
        <button type="button" autofocus @click="dialog.close()">{{ t('delete.cancel') }}</button>
        <button class="danger" type="button" :disabled="busy" @click="confirm">{{ t('delete.confirm') }}</button>
      </div>
    </template>
  </dialog>
</template>
