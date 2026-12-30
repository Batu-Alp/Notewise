// Turkish lower-casing would turn "API" into "apı", so case, accents and the
// dotless ı are all folded to plain letters.
export function fold(text) {
  return text.toLowerCase().normalize('NFD').replace(/\p{M}/gu, '').replaceAll('ı', 'i')
}

const isWordEnd = (text) => /[\p{L}\p{N}]$/u.test(text)
const startsAsWord = (text) => /^[\p{L}\p{N}]/u.test(text)

/** Finds where a word starts with the given one: "olay" is in "olaylar", not in "kolay". */
function indexWord(text, word, from = 0) {
  let at = text.indexOf(word, from)
  while (at > 0 && startsAsWord(word) && isWordEnd(text.slice(Math.max(0, at - 2), at))) {
    at = text.indexOf(word, at + word.length)
  }
  return at
}

const wordsOf = (query) => fold(query).split(/\s+/).filter(Boolean)

/** Splits a text into [{text, hit}], where the hits are words of the query. */
export function highlight(text, query) {
  const letters = [...text]
  const origin = [] // the letter that each character of the folded text is from
  const folded = letters.map((letter, i) => {
    const plain = fold(letter)
    for (let n = 0; n < plain.length; n++) origin.push(i)
    return plain
  }).join('')

  const hits = letters.map(() => false)
  for (const word of wordsOf(query)) {
    for (let at = indexWord(folded, word); at >= 0; at = indexWord(folded, word, at + word.length)) {
      hits.fill(true, origin[at], origin[at + word.length - 1] + 1)
    }
  }
  const parts = []
  letters.forEach((letter, i) => {
    if (i && hits[i] === hits[i - 1]) parts.at(-1).text += letter
    else parts.push({ text: letter, hit: hits[i] })
  })
  return parts
}

/** Returns the notes with every word of the query in the title or channel. */
export function filterNotes(notes, query) {
  const words = wordsOf(query)
  return notes.filter((note) => {
    const text = fold(`${note.title} ${note.channel}`)
    return words.every((word) => indexWord(text, word) >= 0)
  })
}
