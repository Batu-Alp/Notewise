<script setup>
import { computed, onUnmounted, ref, watch } from 'vue'
import { t } from '../i18n.js'
import { orderJobs } from '../lib/jobs.js'
import { hasActiveJob, state } from '../state.js'
import JobItem from './JobItem.vue'
import UploadItem from './UploadItem.vue'

const RECENT = 5

const showAll = ref(false)
const jobs = computed(() => {
  const { active, finished } = orderJobs(state.jobs ?? [])
  return {
    shown: [...active, ...(showAll.value ? finished : finished.slice(0, RECENT))],
    hidden: !showAll.value && finished.length > RECENT,
    total: active.length + finished.length,
  }
})

const now = ref(Date.now())
let timer = null
watch(hasActiveJob, (active) => {
  clearInterval(timer)
  now.value = Date.now()
  if (active) timer = setInterval(() => { now.value = Date.now() }, 1000)
}, { immediate: true })
onUnmounted(() => clearInterval(timer))
</script>

<template>
  <section class="jobs" aria-labelledby="jobs-title">
    <h2 id="jobs-title">{{ t('jobs.title') }}</h2>
    <p v-if="state.jobs?.length === 0 && !state.upload" class="quiet">{{ t('jobs.empty') }}</p>
    <ul>
      <UploadItem v-if="state.upload" :upload="state.upload" />
      <JobItem v-for="job in jobs.shown" :key="job.id" :job="job" :now="now" />
    </ul>
    <button v-if="jobs.hidden" type="button" @click="showAll = true">
      {{ t('jobs.showAll', { count: jobs.total }) }}
    </button>
  </section>
</template>
