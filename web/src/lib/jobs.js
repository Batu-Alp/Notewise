export const isActive = (job) => job.status === 'queued' || job.status === 'running'
export const canRetry = (job) => ['failed', 'cancelled', 'interrupted'].includes(job.status)

/** The message key that says what a job is doing or how it ended. */
export function stateKey(job) {
  if (job.status === 'running') return job.stage ? `stage.${job.stage}` : 'stage.starting'
  if (job.status === 'done' && job.note_id === null) return 'status.noteDeleted'
  return `status.${job.status}`
}

/** The running job, then the queue in the order it will run, then finished jobs. */
export function orderJobs(jobs) {
  const queued = jobs.filter((j) => j.status === 'queued')
  return {
    active: [...jobs.filter((j) => j.status === 'running'), ...queued.sort((a, b) => a.id - b.id)],
    finished: jobs.filter((j) => !isActive(j)),
  }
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
