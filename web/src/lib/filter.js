// Turkish lower-casing would turn "API" into "apı", so case, accents and the
// dotless ı are all folded to plain letters.
export function fold(text) {
  return text.toLowerCase().normalize('NFD').replace(/\p{M}/gu, '').replaceAll('ı', 'i')
}

/** Returns the notes that contain every word of the query. */
export function filterNotes(notes, query) {
  const words = fold(query).split(/\s+/).filter(Boolean)
  return notes.filter((note) => {
    const text = fold(`${note.title} ${note.channel}`)
    return words.every((word) => text.includes(word))
  })
}
