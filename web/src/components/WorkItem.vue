<script setup>
import { computed, ref, watch } from 'vue'
import { detailName, errorText, lang, t } from '../i18n.js'
import { clock, elapsed, languageName, percent } from '../lib/format.js'
import { stepOf, STEPS } from '../lib/jobs.js'
import { cancelJob } from '../state.js'
import { translate } from '../messages.js'
import AppIcon from './AppIcon.vue'

const props = defineProps({
  job: { type: Object, required: true },
  now: { type: Number, required: true },
})

const cancelling = ref(false)
const problem = ref('')
const running = computed(() => props.job.status === 'running')
const step = computed(() => stepOf(props.job))
const hint = computed(() => translate(lang.value, `hint.${props.job.stage}`))
const time = computed(() => clock(elapsed(props.job, props.now) ?? 0))

async function cancel() {
  cancelling.value = true
  problem.value = ''
  try {
    await cancelJob(props.job.id)
  } catch (error) {
    cancelling.value = false
    problem.value = errorText(error)
  }
}
// A cancelled job can go on for a moment. After a retry it is the same job.
watch(() => props.job.status, () => { cancelling.value = false })
</script>

<template>
  <li class="card job">
    <div class="job-head">
      <div>
        <p class="name">{{ job.title || job.input }}</p>
        <p class="quiet">{{ languageName(job.language, lang) }} · {{ detailName(job.detail) }}</p>
      </div>
      <button type="button" :disabled="cancelling" @click="cancel">{{ t(cancelling ? 'work.cancelling' : 'work.cancel') }}</button>
    </div>
    <template v-if="running">
      <ol class="steps">
        <li
          v-for="(name, i) in STEPS" :key="name"
          :class="{ done: i < step, current: i === step }"
          :aria-current="i === step ? 'step' : undefined"
        >
          <span class="dot"><AppIcon v-if="i < step" name="check" /><template v-else>{{ i + 1 }}</template></span>
          <span>{{ t(`step.${name}`) }}{{ i === step && job.percent !== null ? ` ${percent(job.percent, lang)}` : '' }}</span>
        </li>
      </ol>
      <progress :value="job.percent ?? undefined" max="100" :aria-label="t('work.progress')"></progress>
      <p class="quiet foot"><span>{{ hint }}</span> <span class="time">{{ t('work.elapsed', { time }) }}</span></p>
    </template>
    <p v-else class="quiet">{{ t('work.queued') }}</p>
    <p v-if="problem" class="problem" role="alert">{{ problem }}</p>
  </li>
</template>
