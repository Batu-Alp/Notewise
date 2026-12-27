import assert from 'node:assert/strict'
import { test } from 'node:test'
import { remember, resumeAt, validSpeed } from '../src/lib/playback.js'

test('only offered speeds are used', () => {
  assert.deepEqual([1.25, 7, null, '1.5'].map(validSpeed), [1.25, 1, 1, 1])
})

test('each note goes on where it was stopped', () => {
  let saved = remember(null, 1, 42.9, 300)
  saved = remember(saved, 2, 100, 300)
  saved = remember(saved, 1, 60, 300)
  assert.deepEqual(saved, [[2, 100], [1, 60]])
  assert.equal(resumeAt(saved, 1, 300), 60)
  assert.equal(resumeAt(saved, 3, 300), 0)
  assert.equal(resumeAt(null, 1, 300), 0)
  assert.equal(resumeAt(saved, 2, 90), 0) // the new recording is shorter
})

test('the start and the end are not remembered', () => {
  const saved = [[1, 60]]
  assert.deepEqual(remember(saved, 1, 2, 300), [])
  assert.deepEqual(remember(saved, 1, 299, 300), [])
})

test('old positions are dropped', () => {
  let saved = []
  for (let id = 1; id <= 101; id++) saved = remember(saved, id, 10, 300)
  assert.equal(saved.length, 100)
  assert.equal(resumeAt(saved, 1, 300), 0)
})
