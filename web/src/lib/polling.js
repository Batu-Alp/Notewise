const ACTIVE_MS = 1000
const OFFLINE_MS = 5000

/** Milliseconds until the next poll, or null to stop. */
export function nextDelay({ visible, offline, active }) {
  if (!visible) return null
  if (offline) return OFFLINE_MS
  return active ? ACTIVE_MS : null
}

/**
 * Runs poll() one at a time for as long as nextDelay(state()) allows. now()
 * polls at once; during a request it asks for one more afterwards, because the
 * answer on its way may be older than the change that called now().
 */
export function createPoller({ poll, state, setTimer = setTimeout, clearTimer = clearTimeout }) {
  let timer = null
  let running = false
  let again = false

  async function now() {
    clearTimer(timer)
    if (running) {
      again = true
      return
    }
    running = true
    do {
      again = false
      await poll()
    } while (again)
    running = false
    const delay = nextDelay(state())
    if (delay !== null) timer = setTimer(tick, delay)
  }

  function tick() {
    if (nextDelay(state()) !== null) return now()
  }

  return { now }
}
