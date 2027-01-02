import assert from 'node:assert/strict'
import { test } from 'node:test'
import { byPinAndDate } from '../src/lib/order.js'

test('pinned notes come first, then the newest', () => {
  const note = (id, day, pinned = false) => ({ id, pinned, created_at: `2026-12-${day}T10:00:00Z` })
  const notes = [note(1, 20), note(2, 21, true), note(3, 23), note(4, 23), note(5, 22, true)]
  assert.deepEqual(notes.sort(byPinAndDate).map((n) => n.id), [5, 2, 4, 3, 1])
})
