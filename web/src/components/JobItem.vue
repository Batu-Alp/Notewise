<script setup>
import { computed, ref, watch } from 'vue'
import { detailName, errorText, lang, t } from '../i18n.js'
import { clock, elapsed, languageName, percent } from '../lib/format.js'
import { canRetry, isActive, stateKey } from '../lib/jobs.js'
import { noteHash } from '../lib/route.js'
import { cancelJob, retryJob } from '../state.js'

const props = defineProps({
  job: { type: Object, required: true },
  now: { type: Number, required: true },
})

const requested = ref('') // the action that waits for the job to change
const problem = ref('')
const active = computed(() => isActive(props.job))
const time = computed(() => {
  const seconds = elapsed(props.job, props.now)
  return seconds === null ? '' : t(active.value ? 'jobs.elapsed' : 'jobs.took', { time: clock(seconds) })
})

// A cancelled job can keep running for a moment.
watch(() => props.job.status, () => {
  requested.value = ''
  problem.value = ''
})

async function run(name, action) {
  requested.value = name
  problem.value = ''
  try {
    await action(props.job.id)
  } catch (error) {
    requested.value = ''
    problem.value = errorText(error)
  }
}
</script>

<template>
  <li class="job" :class="job.status">
    <p class="name">{{ job.title || job.input }}</p>
    <p class="state">
      <mark v-if="job.status === 'running'">{{ t(stateKey(job)) }}</mark>
      <span v-else class="outcome">{{ t(stateKey(job)) }}</span>
      <span v-if="job.percent !== null" class="percent">{{ percent(job.percent, lang) }}</span>
      <span v-if="time" class="quiet">{{ time }}</span>
      <span class="quiet">{{ languageName(job.language, lang) }}, {{ detailName(job.detail).toLocaleLowerCase(lang) }}</span>
    </p>
    <progress v-if="job.percent !== null" :value="job.percent" max="100" :aria-label="t('jobs.progress')"></progress>
    <p v-if="job.stage === 'loading_model'">{{ t('jobs.modelHint') }}</p>
    <p v-if="job.error" class="problem" lang="en">{{ job.error }}</p>
    <p v-if="problem" class="problem" role="alert">{{ problem }}</p>
    <div class="actions">
      <a v-if="job.note_id !== null" :href="noteHash(job.note_id)">{{ t('jobs.open') }}</a>
      <button v-if="active" type="button" :disabled="requested !== ''" @click="run('cancel', cancelJob)">
        {{ t(requested ? 'jobs.cancelling' : 'jobs.cancel') }}
      </button>
      <button v-if="canRetry(job)" type="button" :disabled="requested !== ''" @click="run('retry', retryJob)">
        {{ t('jobs.retry') }}
      </button>
    </div>
  </li>
</template>
