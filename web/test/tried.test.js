import assert from 'node:assert/strict'
import { test } from 'node:test'
import { setTried } from '../src/lib/tried.js'

test('things are ticked and unticked for each note', () => {
  let tried = setTried(null, 1, 'a', true)
  tried = setTried(tried, 1, 'b', true)
  tried = setTried(tried, 1, 'b', true)
  tried = setTried(tried, 2, 'a', true)
  assert.deepEqual(tried, { 1: ['a', 'b'], 2: ['a'] })
  tried = setTried(tried, 1, 'a', false)
  assert.deepEqual(tried, { 1: ['b'], 2: ['a'] })
  assert.deepEqual(setTried(tried, 2, 'a', false), { 1: ['b'] })
})
