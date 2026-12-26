<script setup>
import { computed, onUnmounted, ref, watch } from 'vue'
import { t } from '../i18n.js'
import { activeJobs } from '../lib/jobs.js'
import { hasActiveJob, problems, state } from '../state.js'
import ProblemItem from './ProblemItem.vue'
import UploadItem from './UploadItem.vue'
import WorkItem from './WorkItem.vue'

const active = computed(() => activeJobs(state.jobs ?? []))

const now = ref(Date.now())
let timer = null
watch(hasActiveJob, (value) => {
  clearInterval(timer)
  now.value = Date.now()
  if (value) timer = setInterval(() => { now.value = Date.now() }, 1000)
}, { immediate: true })
onUnmounted(() => clearInterval(timer))
</script>

<template>
  <section v-if="state.upload || active.length" class="work" aria-labelledby="work-title">
    <h2 id="work-title">{{ t('work.title') }}</h2>
    <ul>
      <UploadItem v-if="state.upload" :upload="state.upload" />
      <WorkItem v-for="job in active" :key="job.id" :job="job" :now="now" />
    </ul>
  </section>
  <section v-if="problems.length" id="problems" class="work" aria-labelledby="problems-title">
    <h2 id="problems-title">{{ t('problem.title') }}</h2>
    <ul>
      <ProblemItem v-for="job in problems" :key="job.id" :job="job" />
    </ul>
  </section>
</template>
