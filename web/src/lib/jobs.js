export const isActive = (job) => job.status === 'queued' || job.status === 'running'

export const STEPS = ['fetch', 'listen', 'write']
const STEP_OF_STAGE = { loading_model: 1, transcribing: 1, writing: 2 }

/** The index in STEPS of what a running job is doing. */
export const stepOf = (job) => STEP_OF_STAGE[job.stage] ?? 0

/** The running job, then the queue in the order it will run. */
export function activeJobs(jobs) {
  const queued = jobs.filter((j) => j.status === 'queued')
  return [...jobs.filter((j) => j.status === 'running'), ...queued.sort((a, b) => a.id - b.id)]
}

/** Names one end of a job, so that a second failure is shown again. */
export const endKey = (job) => `${job.id}@${job.finished_at}`

/**
 * The jobs that went wrong and still matter: not dismissed, and not started
 * again as a newer job. Cancelled jobs are what the user wanted.
 */
export function openProblems(jobs, dismissed) {
  const same = (a, b) => a.video_id === b.video_id && a.language === b.language && a.detail === b.detail
  return jobs.filter((job) => (job.status === 'failed' || job.status === 'interrupted')
    && !dismissed.includes(endKey(job))
    && !jobs.some((other) => other.id > job.id && same(other, job)))
}

/**
 * Updates the set of job ids that are still going and returns the jobs that
 * ended since the last call. Jobs that had ended before the page was opened
 * are never in the set, so they are not announced.
 */
export function takeEnded(watched, jobs) {
  const ended = []
  for (const job of jobs) {
    if (isActive(job)) watched.add(job.id)
    else if (watched.delete(job.id)) ended.push(job)
  }
  return ended
}
