import assert from 'node:assert/strict'
import { test } from 'node:test'
import { createPoller, nextDelay } from '../src/lib/polling.js'

test('when to poll next', () => {
  assert.equal(nextDelay({ visible: true, offline: false, active: true }), 1000)
  assert.equal(nextDelay({ visible: true, offline: false, active: false }), null)
  assert.equal(nextDelay({ visible: true, offline: true, active: false }), 5000)
  assert.equal(nextDelay({ visible: false, offline: false, active: true }), null)
  assert.equal(nextDelay({ visible: false, offline: true, active: true }), null)
})

function setup() {
  const s = { visible: true, offline: false, active: true }
  const timers = new Map()
  let ids = 0
  const waiting = []
  const poller = createPoller({
    poll: () => new Promise((resolve) => waiting.push(resolve)),
    state: () => s,
    setTimer: (fn, ms) => (timers.set(++ids, { fn, ms }), ids),
    clearTimer: (id) => timers.delete(id),
  })
  const answer = async () => {
    waiting.shift()()
    await new Promise(setImmediate)
  }
  return { s, timers, waiting, poller, answer }
}

test('one timer follows each answer', async () => {
  const { timers, poller, answer, s } = setup()
  poller.now()
  assert.equal(timers.size, 0)
  await answer()
  assert.deepEqual([...timers.values()].map((t) => t.ms), [1000])
  s.active = false
  poller.now()
  assert.equal(timers.size, 0)
  await answer()
  assert.equal(timers.size, 0)
})

test('now() during a request asks once more afterwards', async () => {
  const { waiting, poller, answer } = setup()
  poller.now()
  poller.now()
  poller.now()
  assert.equal(waiting.length, 1)
  await answer()
  assert.equal(waiting.length, 1)
  await answer()
  assert.equal(waiting.length, 0)
})

test('a timer does nothing when the page is hidden meanwhile', async () => {
  const { s, timers, waiting, poller, answer } = setup()
  poller.now()
  await answer()
  s.visible = false
  ;[...timers.values()][0].fn()
  assert.equal(waiting.length, 0)
})
