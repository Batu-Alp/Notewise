/**
 * The things to try that are ticked, by note ID. They are kept by their text, so
 * a note that was written again does not show ticks on other things.
 */
export function setTried(tried, noteId, thing, done) {
  const others = (tried?.[noteId] ?? []).filter((t) => t !== thing)
  const { [noteId]: _, ...rest } = tried ?? {}
  const things = done ? [...others, thing] : others
  return things.length ? { ...rest, [noteId]: things } : rest
}
