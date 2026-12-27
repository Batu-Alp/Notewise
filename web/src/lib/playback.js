export const SPEEDS = [1, 1.25, 1.5]

const MAX_REMEMBERED = 100
const EDGE_SECONDS = 5

/** The saved speed if it is still offered. */
export const validSpeed = (saved) => (SPEEDS.includes(saved) ? saved : 1)

/**
 * Positions are [note ID, seconds] pairs, the latest last. A recording that has
 * hardly begun or is almost over starts from the beginning next time.
 */
export function remember(positions, noteId, seconds, duration) {
  const others = (positions ?? []).filter(([id]) => id !== noteId)
  if (seconds < EDGE_SECONDS || seconds > duration - EDGE_SECONDS) return others
  return [...others, [noteId, Math.floor(seconds)]].slice(-MAX_REMEMBERED)
}

/** Where to go on. The audio may have been made again and be shorter now. */
export function resumeAt(positions, noteId, duration) {
  const seconds = positions?.find(([id]) => id === noteId)?.[1] ?? 0
  return seconds > duration - EDGE_SECONDS ? 0 : seconds
}
