<script setup>
import { computed, ref } from 'vue'
import { errorText, t } from '../i18n.js'
import { problemKey } from '../lib/problems.js'
import { dismissProblem, retryJob } from '../state.js'
import AppIcon from './AppIcon.vue'

const props = defineProps({ job: { type: Object, required: true } })
const busy = ref(false)
const problem = ref('')
const key = computed(() => problemKey(props.job))
// The same file would fail in the same way again.
const hopeless = computed(() => ['problem.notMedia', 'problem.silent', 'problem.fileGone'].includes(key.value))

async function retry() {
  busy.value = true
  problem.value = ''
  try {
    await retryJob(props.job.id)
  } catch (error) {
    problem.value = errorText(error)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <li class="card job failed">
    <div class="job-head">
      <div>
        <p class="name">{{ job.title || job.input }}</p>
        <p>{{ t(key) }}</p>
      </div>
      <div class="actions">
        <button v-if="!hopeless" type="button" :disabled="busy" @click="retry">{{ t('app.retry') }}</button>
        <button class="icon" type="button" :aria-label="t('app.close')" :title="t('app.close')" @click="dismissProblem(job)">
          <AppIcon name="close" />
        </button>
      </div>
    </div>
    <p v-if="problem" class="problem" role="alert">{{ problem }}</p>
    <details v-if="job.error">
      <summary>{{ t('problem.technical') }}</summary>
      <code lang="en">{{ job.error }}</code>
    </details>
  </li>
</template>
